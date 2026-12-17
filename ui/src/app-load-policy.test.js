import { describe, expect, test } from "bun:test"
import * as appPolicy from "./app-load-policy"
import * as adminTypes from "./admin-types"

import {
  adminDataResources,
  adminPollingResources,
  adminRunnerRequestsPath,
  collectAdminRunnerPoll,
  createAutomaticPageLoadGate,
  createUserRunnerPageGate,
  mergeAdminRunnerPages,
  reconcileAdminRunnerPages,
  shouldPollAdminSection,
  shouldPollUserRoute,
  userDataResources,
  userPollingResources,
  userRunnerRequestLimit,
  userRunnerRequestsPath,
} from "./app-load-policy"

describe("app load policy", () => {
  test.each([
    ["overview", ["runner_requests", "runner_request_metrics", "runner_specs"]],
    ["runner_requests", ["runner_requests", "runner_request_metrics", "runner_specs"]],
    ["runner_specs", ["runner_specs"]],
    ["audit", ["audit_events"]],
    ["accounts", []],
    ["github_accounts", []],
    ["sandbox_service", []],
    ["cache_service", []],
    ["match", []],
    ["diagnostics", []],
  ])("loads only data used by the %s admin section", (section, expected) => {
    expect(adminDataResources(section)).toEqual(expected)
  })

  test("polls only dynamic admin request surfaces", () => {
    expect(shouldPollAdminSection("overview")).toBe(true)
    expect(shouldPollAdminSection("runner_requests")).toBe(true)
    expect(shouldPollAdminSection("runner_specs")).toBe(false)
    expect(shouldPollAdminSection("audit")).toBe(false)
    expect(adminPollingResources("overview")).toEqual(["runner_requests", "runner_request_metrics"])
    expect(adminPollingResources("runner_requests")).toEqual(["runner_requests", "runner_request_metrics"])
    expect(adminPollingResources("runner_specs")).toEqual([])
  })

  test("merges polled admin rows without losing loaded history", () => {
    const existing = [
      { id: "older", status: "completed", runner_name: "older" },
      { id: "same", status: "running", runner_name: "same" },
    ]
    const latest = [
      { id: "new", status: "queued", runner_name: "new" },
      { id: "same", status: "completed", runner_name: "same" },
    ]
    expect(mergeAdminRunnerPages(latest, existing)).toEqual([
      latest[0],
      latest[1],
      existing[0],
    ])
  })

  test("reconciles the loaded admin window when polling reaches its boundary", () => {
    const existing = [
      { id: "older", status: "running", runner_name: "older" },
      { id: "removed", status: "running", runner_name: "removed" },
    ]
    const latest = [
      { id: "new", status: "queued", runner_name: "new" },
      { id: "older", status: "completed", runner_name: "older" },
    ]
    expect(reconcileAdminRunnerPages(latest, existing, true)).toEqual([
      latest[0],
      latest[1],
    ])
    expect(reconcileAdminRunnerPages(latest, existing, false)).toEqual([
      latest[0],
      latest[1],
      existing[1],
    ])
  })

  test("polls across new head pages until the loaded history boundary", async () => {
    const calls = []
    const pages = new Map([
      [null, { items: [{ id: "new-2" }, { id: "new-1" }], nextCursor: "head-2", hasMore: true }],
      ["head-2", { items: [{ id: "loaded-newest", status: "completed" }, { id: "loaded-oldest", status: "completed" }], nextCursor: "head-3", hasMore: true }],
    ])
    const result = await collectAdminRunnerPoll(async (cursor = null) => {
      calls.push(cursor)
      return pages.get(cursor)
    }, {
      items: [{ id: "loaded-newest", status: "running" }, { id: "loaded-oldest", status: "running" }],
      nextCursor: "loaded-history",
      hasMore: true,
    })

    expect(calls).toEqual([null, "head-2"])
    expect(result.items.map((runner) => runner.id)).toEqual(["new-2", "new-1", "loaded-newest", "loaded-oldest"])
    expect(result.items[2].status).toBe("completed")
    expect(result.nextCursor).toBe("loaded-history")
    expect(result.hasMore).toBe(true)
    expect(result.preservePagination).toBe(true)
  })

  test("rebuilds the filtered window when its previous boundary no longer matches", async () => {
    const result = await collectAdminRunnerPoll(async (cursor = null) => cursor === null
      ? { items: [{ id: "still-running" }], nextCursor: "older", hasMore: true }
      : { items: [{ id: "older-running" }], nextCursor: null, hasMore: false }, {
      items: [{ id: "still-running" }, { id: "finished-oldest" }],
      nextCursor: "loaded-history",
      hasMore: true,
    })

    expect(result.items.map((runner) => runner.id)).toEqual(["still-running", "older-running"])
    expect(result.nextCursor).toBeNull()
    expect(result.hasMore).toBe(false)
    expect(result.preservePagination).toBe(false)
  })

  test("includes older requests that newly match an exhausted filtered list", async () => {
    const result = await collectAdminRunnerPoll(async () => ({
      items: [{ id: "loaded-oldest" }, { id: "newly-matching-older" }],
      nextCursor: null,
      hasMore: false,
    }), {
      items: [{ id: "loaded-oldest" }],
      nextCursor: null,
      hasMore: false,
    })

    expect(result.items.map((runner) => runner.id)).toEqual(["loaded-oldest", "newly-matching-older"])
    expect(result.hasMore).toBe(false)
    expect(result.preservePagination).toBe(false)
  })

  test("empty initial polling reads only the first page", async () => {
    let calls = 0
    const result = await collectAdminRunnerPoll(async () => {
      calls++
      return { items: [{ id: "new" }], nextCursor: "older", hasMore: true }
    }, { items: [], nextCursor: null, hasMore: true })
    expect(calls).toBe(1)
    expect(result.items).toEqual([{ id: "new" }])
    expect(result.nextCursor).toBe("older")
    expect(result.hasMore).toBe(true)
  })

  test("a vanished filter boundary rebuilds a bounded window with a valid continuation", async () => {
    const calls = []
    const result = await collectAdminRunnerPoll(async (cursor) => {
      calls.push(cursor)
      return { items: [{ id: `page-${calls.length}` }], nextCursor: `cursor-${calls.length}`, hasMore: true }
    }, { items: [{ id: "no-longer-matching" }], nextCursor: "old", hasMore: true })
    expect(calls).toEqual([null, "cursor-1", "cursor-2", "cursor-3", "cursor-4"])
    expect(result.items).toHaveLength(5)
    expect(result).toMatchObject({ nextCursor: "cursor-5", hasMore: true, preservePagination: false, windowReset: true })
  })

  test("rejects a repeated cursor instead of looping or publishing duplicate pages", async () => {
    await expect(collectAdminRunnerPoll(async () => ({ items: [], nextCursor: "same", hasMore: true }), {
      items: [{ id: "old" }], nextCursor: "old-cursor", hasMore: true,
    })).rejects.toThrow("Repeated Runner request cursor")
  })

  test("suspends automatic page loading after a failure until a manual retry", () => {
    const gate = createAutomaticPageLoadGate()
    expect(gate.begin()).toBe(true)
    expect(gate.begin()).toBe(false)
    gate.finish(false)
    expect(gate.begin()).toBe(false)
    expect(gate.begin(true)).toBe(true)
    gate.finish(true)
    expect(gate.begin()).toBe(true)
    gate.reset()
    expect(gate.begin()).toBe(true)
  })

  test("builds filtered admin Runner request pages without client-side truncation", () => {
    expect(adminRunnerRequestsPath({
      status: "failed",
      repository: "octo/older repo",
      runnerSpec: "large",
      limit: 100,
      cursor: "next-page",
    })).toBe("/runner_requests?limit=100&cursor=next-page&status=failed&repository_full_name=octo%2Folder+repo&runner_spec_name=large")
    expect(adminRunnerRequestsPath({
      status: "all",
      repository: "all",
      runnerSpec: "all",
    })).toBe("/runner_requests?limit=100")
  })

  test.each([
    ["/", []],
    ["/jobs", ["github_app", "runner_requests", "onboarding"]],
    ["/github/pulls/octo/repo/12/jobs", ["github_app", "runner_requests", "onboarding"]],
    ["/github/runs/octo/repo/34/jobs", ["github_app", "runner_requests", "onboarding"]],
    ["/github/branches/octo/repo/deadbeef/jobs", ["github_app", "runner_requests", "onboarding"]],
    ["/jobs/manual/octo/repo/manual-1", ["github_app", "runner_requests", "onboarding"]],
    ["/repositories", ["github_app", "preferences", "onboarding"]],
    ["/deployments", []],
    ["/deployments/new", ["github_app"]],
    ["/deployments/deployment-123", []],
    ["/runner-specs", []],
    ["/account/repositories", ["github_app", "preferences", "onboarding"]],
    ["/organizations/octo/repositories", ["github_app", "preferences", "onboarding"]],
    ["/account/preferences", ["github_app", "preferences", "onboarding"]],
    ["/organizations/octo/sandbox-templates", ["github_app", "preferences", "onboarding"]],
    ["/account/runner-specs", ["github_app", "preferences", "onboarding"]],
    ["/organizations/octo/runner-specs", ["github_app", "preferences", "onboarding"]],
    ["/organizations/octo/fork-sponsorship", ["github_app", "preferences", "onboarding"]],
    ["/jobs/job-1", []],
    ["/admin/", []],
  ])("loads only data used by user route %s", (path, expected) => {
    expect(userDataResources(path)).toEqual(expected)
  })

  test.each([
    ["/jobs", "/user/github-app"],
    ["/repositories", "/user/github-app"],
    ["/account/preferences", "/user/github-app?include=settings"],
    ["/organizations/qbox/sandbox-templates", "/user/github-app?include=settings"],
    ["/organizations/qbox/fork-sponsorship", "/user/github-app?include=settings"],
  ])("loads Settings manageability only for Settings route %s", (path, expected) => {
    expect(appPolicy.userGitHubAppPath?.(path)).toBe(expected)
  })

  test("polls only user job-list routes", () => {
    expect(shouldPollUserRoute("/")).toBe(false)
    expect(shouldPollUserRoute("/jobs")).toBe(true)
    expect(shouldPollUserRoute("/github/pulls/octo/repo/12/jobs")).toBe(true)
    expect(shouldPollUserRoute("/repositories")).toBe(false)
    expect(shouldPollUserRoute("/account/preferences")).toBe(false)
    expect(shouldPollUserRoute("/jobs/job-1")).toBe(false)
    expect(userPollingResources("/")).toEqual([])
    expect(userPollingResources("/jobs")).toEqual(["runner_requests"])
    expect(userPollingResources("/repositories")).toEqual([])
  })

  test("keeps the jobs home light while making stable job routes resolve the bounded history", () => {
    expect(userRunnerRequestLimit("/jobs", false)).toBe(25)
    expect(userRunnerRequestLimit("/jobs", true)).toBe(100)
    expect(userRunnerRequestLimit("/github/pulls/octo/repo/12/jobs", false)).toBe(500)
    expect(userRunnerRequestLimit("/github/pulls/octo/repo/12/jobs", true)).toBe(500)
    expect(userRunnerRequestLimit("/jobs/manual/octo/repo/manual-1", true)).toBe(500)
    expect(userRunnerRequestsPath(500, 0)).toBe("/user/runner_requests?limit=500&offset=0")
  })

  test("allows polling and history after initial page completion or failure", () => {
    const gate = createUserRunnerPageGate()
    const initial = gate.begin()
    gate.finish(initial)
    const poll = gate.begin()
    expect(poll).not.toBeNull()
    gate.finish(poll)
    const history = gate.begin("history")
    expect(history).not.toBeNull()
    expect(gate.begin()).toBeNull()
    expect(gate.begin("history")).toBeNull()
    gate.finish(history)
    const retry = gate.begin()
    expect(retry).not.toBeNull()
    gate.finish(retry)
    expect(gate.begin()).not.toBeNull()
  })

  test("a stale completion cannot release another route's history request", () => {
    const gate = createUserRunnerPageGate()
    const stale = gate.begin("history")
    gate.reset()
    const current = gate.begin("history")
    gate.finish(stale)
    expect(gate.isCurrent(stale)).toBe(false)
    expect(gate.begin()).toBeNull()
    gate.finish(current)
    expect(gate.begin()).not.toBeNull()
  })

  test("keeps an older poll from overwriting manual history", () => {
    const gate = createUserRunnerPageGate()
    const poll = gate.begin()
    const history = gate.begin("history")
    expect(history).not.toBeNull()
    expect(gate.isCurrent(poll)).toBe(false)
    expect(gate.isCurrent(history)).toBe(true)
    gate.finish(history)
    const nextPoll = gate.begin()
    expect(gate.isCurrent(nextPoll)).toBe(true)
  })

  test("classifies public, protected, admin, and unknown routes explicitly", () => {
    expect(appPolicy.appRouteAccess?.("/")).toBe("public")
    expect(appPolicy.appRouteAccess?.("/docs")).toBe("public")
    expect(appPolicy.appRouteAccess?.("/docs/getting-started/hosted")).toBe("public")
    expect(appPolicy.appRouteAccess?.("/docs/getting-started/deploy")).toBe("public")
    expect(appPolicy.appRouteAccess?.("/docs/guides/workflow")).toBe("public")
    expect(appPolicy.appRouteAccess?.("/docs/guides/fork-sponsorship")).toBe("public")
    expect(appPolicy.appRouteAccess?.("/docs/guides/cache")).toBe("public")
    expect(appPolicy.appRouteAccess?.("/docs/guides/custom-templates")).toBe("public")
    expect(appPolicy.appRouteAccess?.("/docs/troubleshooting")).toBe("public")
    expect(appPolicy.appRouteAccess?.("/docs/reference/runner-labels")).toBe("public")
    expect(appPolicy.appRouteAccess?.("/jobs")).toBe("user")
    expect(appPolicy.appRouteAccess?.("/jobs/job-1")).toBe("user")
    expect(appPolicy.appRouteAccess?.("/github/pulls/octo/repo/12/jobs")).toBe("user")
    expect(appPolicy.appRouteAccess?.("/runner-specs")).toBe("user")
    expect(appPolicy.appRouteAccess?.("/deployments")).toBe("user")
    expect(appPolicy.appRouteAccess?.("/deployments/new")).toBe("user")
    expect(appPolicy.deploymentIDFromPath("/deployments/new")).toBeUndefined()
    expect(appPolicy.appRouteAccess?.("/deployments/deployment-123")).toBe("user")
    expect(appPolicy.deploymentIDFromPath("/deployments/deployment-123")).toBe("deployment-123")
    expect(appPolicy.appRouteAccess?.("/deployments/deployment-123/unknown")).toBe("not-found")
    expect(appPolicy.appRouteAccess?.("/account/preferences")).toBe("user")
    expect(appPolicy.appRouteAccess?.("/account/runner-specs")).toBe("user")
    expect(appPolicy.appRouteAccess?.("/organizations/octo/runner-specs")).toBe("user")
    expect(appPolicy.appRouteAccess?.("/organizations/octo/fork-sponsorship")).toBe("user")
    expect(appPolicy.appRouteAccess?.("/account/runner-types")).toBe("not-found")
    expect(appPolicy.appRouteAccess?.("/organizations/octo/runner-types")).toBe("not-found")
    expect(appPolicy.appRouteAccess?.("/admin/runner_specs")).toBe("admin")
    expect(appPolicy.appRouteAccess?.("/admin/github_accounts")).toBe("admin")
    expect(appPolicy.appRouteAccess?.("/admin/github_accounts/987")).toBe("admin")
    expect(appPolicy.appRouteAccess?.("/admin/runner_requests/101445685709")).toBe("admin")
    expect(appPolicy.appRouteAccess?.("/admin/not-a-section")).toBe("not-found")
    expect(appPolicy.appRouteAccess?.("/docs/not-a-guide")).toBe("not-found")
    expect(appPolicy.appRouteAccess?.("/not-a-route")).toBe("not-found")
  })

  test("resolves only a single encoded runner request path segment", () => {
    expect(adminTypes.runnerRequestIdentifierFromAdminPath?.("/admin/runner_requests/e2b-101445685709")).toBe("e2b-101445685709")
    expect(adminTypes.runnerRequestIdentifierFromAdminPath?.("/admin/runner_requests/request%20one")).toBe("request one")
    expect(adminTypes.runnerRequestIdentifierFromAdminPath?.("/admin/runner_requests/request%2Fextra")).toBe("")
    expect(adminTypes.runnerRequestIdentifierFromAdminPath?.("/admin/runner_requests/%20")).toBe("")
    expect(adminTypes.runnerRequestIdentifierFromAdminPath?.("/admin/runner_requests/request/extra")).toBe("")
  })

  test("resolves only positive numeric GitHub App installation detail paths", () => {
    expect(adminTypes.githubInstallationIDFromAdminPath?.("/admin/github_accounts/987")).toBe(987)
    expect(adminTypes.githubInstallationIDFromAdminPath?.("/admin/github_accounts/0")).toBe(0)
    expect(adminTypes.githubInstallationIDFromAdminPath?.("/admin/github_accounts/-1")).toBe(0)
    expect(adminTypes.githubInstallationIDFromAdminPath?.("/admin/github_accounts/not-a-number")).toBe(0)
    expect(adminTypes.githubInstallationIDFromAdminPath?.("/admin/github_accounts/987/extra")).toBe(0)
    expect(adminTypes.githubInstallationIDFromAdminPath?.("/admin/github_accounts/987%2Frepositories")).toBe(0)
  })

  test("rejects incomplete legacy Jobs routes", () => {
    expect(appPolicy.appRouteAccess?.("/jobs/pulls/octo")).toBe("not-found")
    expect(appPolicy.appRouteAccess?.("/jobs/runs/octo/repo")).toBe("not-found")
    expect(appPolicy.appRouteAccess?.("/jobs/branches/octo/repo/main")).toBe("not-found")
    expect(appPolicy.appRouteAccess?.("/jobs/manual/octo/repo")).toBe("not-found")
  })

  test("builds a same-origin sign-in URL that returns to the protected destination", () => {
    expect(appPolicy.signInURL?.("/jobs/job-1", "?tab=logs")).toBe(
      "/auth/github/login?return_to=%2Fjobs%2Fjob-1%3Ftab%3Dlogs",
    )
  })

  test("does not treat an unchecked session as signed out", () => {
    expect(appPolicy.authRouteViewState?.("checking", false)).toBe("loading")
    expect(appPolicy.authRouteViewState?.("ready", true)).toBe("authenticated")
    expect(appPolicy.authRouteViewState?.("ready", false)).toBe("sign-in")
    expect(appPolicy.authRouteViewState?.("error", false)).toBe("error")
  })

  test("loads optional user resources without failing the primary workspace request", async () => {
    await expect(appPolicy.loadOptionalUserResource?.(Promise.resolve({ status: "pending" }))).resolves.toEqual({
      status: "pending",
    })
    await expect(appPolicy.loadOptionalUserResource?.(Promise.reject(new Error("onboarding unavailable")))).resolves.toBeNull()
  })

  test("accepts results only from the latest user workspace load", () => {
    const gate = appPolicy.createLatestUserLoadGate?.()
    const accountLoad = gate?.begin("miclle:/account/preferences")
    const organizationLoad = gate?.begin("miclle:/organizations/qiniu/preferences")

    expect(gate?.isCurrent(accountLoad)).toBe(false)
    expect(gate?.isCurrent(organizationLoad)).toBe(true)
  })

  test("keeps initial and polling loads current within the same workspace scope", () => {
    const gate = appPolicy.createLatestUserLoadGate?.()
    const initialLoad = gate?.begin("miclle:/jobs")
    const pollingLoad = gate?.begin("miclle:/jobs")

    expect(gate?.isCurrent(initialLoad)).toBe(true)
    expect(gate?.isCurrent(pollingLoad)).toBe(true)
  })

  test("coalesces a Jobs request without letting an older completion release a new session request", () => {
    const gate = appPolicy.createScopedRequestGate?.()
    const oldRequest = gate?.begin("miclle:/jobs")
    expect(oldRequest).toBeTruthy()
    expect(gate?.begin("miclle:/jobs")).toBeNull()
    gate?.reset()
    const newRequest = gate?.begin("miclle:/jobs")
    expect(newRequest).toBeTruthy()
    gate?.finish(oldRequest)
    expect(gate?.begin("miclle:/jobs")).toBeNull()
    gate?.finish(newRequest)
    expect(gate?.begin("miclle:/jobs")).toBeTruthy()
  })

  test("keeps polling history within the configured window", () => {
    const older = Array.from({ length: 500 }, (_, index) => ({ id: `older-${index}` }))
    const next = appPolicy.mergeUserRunnerPages?.([{ id: "newest" }], older)

    expect(next?.length).toBe(500)
    expect(next?.[0]?.id).toBe("newest")
    expect(next?.[499]?.id).toBe("older-498")
  })
})
