import { githubContextFromPath } from "@/github-context-routes"
import { adminSections, githubInstallationIDFromAdminPath, runnerDisplayStatuses, runnerRequestIdentifierFromAdminPath, type AdminSection, type RunnerDisplayStatus, type RunnerState } from "@/admin-types"
import { isSiteDocumentPath } from "@/site-doc-routes"

// The Jobs home only needs enough rows to paint the first viewport. Older
// history is loaded on demand, which keeps the initial response small while
// preserving the bounded history window for stable source routes.
export const userRunnerInitialPageSize = 25
export const userRunnerPollingPageSize = 100
export const userRunnerHistoryWindow = 500
export const adminRunnerRequestPageSize = 100
export const adminRunnerPollPageBudget = 5
export const adminRunnerRefreshWindow = adminRunnerRequestPageSize * adminRunnerPollPageBudget

interface AdminRunnerRequestFilters {
  status: RunnerDisplayStatus | "all"
  repository: string
  runnerSpec: string
}

export interface AdminRunnerRequestSearch extends AdminRunnerRequestFilters {
  lookup: string
}

export interface AdminRunnerRequestListOptions extends AdminRunnerRequestFilters {
  limit?: number
  cursor?: string | null
}

export interface AdminRunnerPage {
  items: RunnerState[]
  nextCursor: string | null
  hasMore: boolean
}

export interface AdminRunnerPollResult extends AdminRunnerPage {
  windowReset?: boolean
  preservePagination: boolean
}

export function adminRunnerRequestSearchFromURL(search: string): AdminRunnerRequestSearch {
  const query = new URLSearchParams(search)
  const status = query.get("status")
  return {
    status: runnerDisplayStatuses.find((value) => value === status) ?? "all",
    repository: query.get("repository_full_name")?.trim() || "all",
    runnerSpec: query.get("runner_spec_name")?.trim() || "all",
    lookup: query.get("runner") ?? "",
  }
}

function setAdminRunnerRequestFilters(query: URLSearchParams, filters: AdminRunnerRequestFilters): void {
  if (filters.status !== "all") query.set("status", filters.status)
  if (filters.repository !== "all") query.set("repository_full_name", filters.repository)
  if (filters.runnerSpec !== "all") query.set("runner_spec_name", filters.runnerSpec)
}

export function adminRunnerRequestSearch(values: AdminRunnerRequestSearch): string {
  const query = new URLSearchParams()
  setAdminRunnerRequestFilters(query, values)
  if (values.lookup) query.set("runner", values.lookup)
  return query.size ? `?${query}` : ""
}

export function adminRunnerRequestDetailPath(id: string, search = ""): string {
  return `/admin/runner_requests/${encodeURIComponent(id)}${search}`
}

export function adminRunnerRequestsPath(options: AdminRunnerRequestListOptions): string {
  const query = new URLSearchParams({
    limit: String(options.limit ?? adminRunnerRequestPageSize),
  })
  if (options.cursor) query.set("cursor", options.cursor)
  setAdminRunnerRequestFilters(query, options)
  return `/runner_requests?${query.toString()}`
}

export type AdminDataResource =
  | "runner_requests"
  | "runner_request_metrics"
  | "runner_specs"
  | "audit_events"

export type UserDataResource = "github_app" | "runner_requests" | "preferences" | "onboarding"
export type AppRouteAccess = "public" | "user" | "admin" | "not-found"
export type AuthSessionCheckStatus = "checking" | "ready" | "error"
export type AuthRouteViewState = "loading" | "authenticated" | "sign-in" | "error"

export function createLatestUserLoadGate() {
  let generation = 0
  let scope = ""
  return {
    begin(nextScope: string) {
      if (nextScope !== scope) {
        generation += 1
        scope = nextScope
      }
      return generation
    },
    current() {
      return generation
    },
    isCurrent(candidate: number | undefined) {
      return candidate === generation
    },
  }
}

// Coalesce requests for the same scope without letting an older completion unlock a newer request.
export function createScopedRequestGate() {
  let active: { scope: string } | null = null
  return {
    begin(scope: string) {
      if (active?.scope === scope) return null
      active = { scope }
      return active
    },
    finish(request: { scope: string } | null | undefined) {
      if (active === request) active = null
    },
    reset() {
      active = null
    },
  }
}

// Keep manual history replacement ahead of an in-flight poll. A poll that
// started before the replacement may finish later with an older snapshot.
export function createUserRunnerPageGate() {
  let generation = 0
  let historyOwner: number | null = null
  return {
    begin(kind: "page" | "history" = "page") {
      if (historyOwner !== null) return null
      generation += 1
      if (kind === "history") historyOwner = generation
      return generation
    },
    isCurrent(candidate: number | null | undefined) {
      return candidate === generation
    },
    finish(candidate: number) {
      if (historyOwner === candidate) historyOwner = null
    },
    reset() {
      generation += 1
      historyOwner = null
    },
  }
}

export function mergeUserRunnerPages(primary: RunnerState[], existing: RunnerState[]): RunnerState[] {
  const merged: RunnerState[] = []
  const seen = new Set<string>()
  for (const runner of [...primary, ...existing]) {
    if (seen.has(runner.id)) continue
    seen.add(runner.id)
    merged.push(runner)
    if (merged.length >= userRunnerHistoryWindow) break
  }
  return merged
}

export function mergeAdminRunnerPages(primary: RunnerState[], existing: RunnerState[]): RunnerState[] {
  const merged: RunnerState[] = []
  const seen = new Set<string>()
  for (const runner of [...primary, ...existing]) {
    if (seen.has(runner.id)) continue
    seen.add(runner.id)
    merged.push(runner)
  }
  return merged
}

export function reconcileAdminRunnerPages(
  primary: RunnerState[],
  existing: RunnerState[],
  completeWindow: boolean,
): RunnerState[] {
  if (!completeWindow) return mergeAdminRunnerPages(primary, existing)
  return mergeAdminRunnerPages(primary, [])
}

export async function collectAdminRunnerPoll(
  requestPage: (cursor?: string | null) => Promise<AdminRunnerPage>,
  current: AdminRunnerPage,
): Promise<AdminRunnerPollResult> {
  const oldestLoadedID = current.items[current.items.length - 1]?.id
  const items: RunnerState[] = []
  let cursor: string | null = null

  // A missing/changed boundary must never turn polling into a full-history scan.
  // Five pages bound both request count and the replacement window to 500 rows.
  const pageBudget = oldestLoadedID ? adminRunnerPollPageBudget : 1
  const visited = new Set<string | null>()
  for (let pageNumber = 0; ; pageNumber += 1) {
    if (visited.has(cursor)) throw new Error("Repeated Runner request cursor")
    visited.add(cursor)
    const page = await requestPage(cursor)
    items.push(...page.items)
    const oldestIndex = oldestLoadedID ? items.findIndex((runner) => runner.id === oldestLoadedID) : -1
    if (oldestIndex >= 0) {
      if (!page.hasMore) {
        return { items, preservePagination: false, nextCursor: null, hasMore: false }
      }
      return {
        items: items.slice(0, oldestIndex + 1),
        preservePagination: true,
        nextCursor: current.nextCursor,
        hasMore: current.hasMore,
      }
    }
    if (!page.hasMore || !page.nextCursor) {
      return { items, preservePagination: false, nextCursor: null, hasMore: false }
    }
    if (pageNumber + 1 >= pageBudget) {
      return { items, preservePagination: false, nextCursor: page.nextCursor, hasMore: true, windowReset: Boolean(oldestLoadedID) }
    }
    cursor = page.nextCursor
  }
}

export function createAutomaticPageLoadGate() {
  let inFlight = false
  let suspended = false
  return {
    begin(manual = false) {
      if (inFlight || (suspended && !manual)) return false
      if (manual) suspended = false
      inFlight = true
      return true
    },
    finish(succeeded: boolean) {
      inFlight = false
      if (!succeeded) suspended = true
    },
    reset() {
      inFlight = false
      suspended = false
    },
  }
}

const adminResourcesBySection: Record<AdminSection, readonly AdminDataResource[]> = {
  reports: [],
  overview: ["runner_requests", "runner_request_metrics", "runner_specs"],
  accounts: [],
  github_accounts: [],
  runner_requests: ["runner_requests", "runner_request_metrics", "runner_specs"],
  runner_specs: ["runner_specs"],
  sandbox_service: [],
  cache_service: [],
  match: [],
  audit: ["audit_events"],
  diagnostics: [],
}

export function adminDataResources(section: AdminSection): AdminDataResource[] {
  return [...adminResourcesBySection[section]]
}

export function shouldPollAdminSection(section: AdminSection): boolean {
  return section === "overview" || section === "runner_requests"
}

export function adminPollingResources(section: AdminSection): AdminDataResource[] {
  return shouldPollAdminSection(section) ? ["runner_requests", "runner_request_metrics"] : []
}

export function userDataResources(path: string): UserDataResource[] {
  if (isUserJobsRoute(path)) return ["github_app", "runner_requests", "onboarding"]
  if (path === "/deployments/new") return ["github_app"]
  if (isDeploymentRoute(path)) return []
  if (path === "/repositories") return ["github_app", "preferences", "onboarding"]
  if (path === "/runner-specs") return []
  if (isAccountSettingsRoute(path)) return ["github_app", "preferences", "onboarding"]
  return []
}

export function userGitHubAppPath(path: string): string {
  return isSandboxSettingsRoute(path)
    ? "/user/github-app?include=settings"
    : "/user/github-app"
}

export function shouldPollUserRoute(path: string): boolean {
  return isUserJobsRoute(path)
}

export function userPollingResources(path: string): UserDataResource[] {
  return shouldPollUserRoute(path) ? ["runner_requests"] : []
}

export async function loadOptionalUserResource<T>(resource: Promise<T>): Promise<T | null> {
  try {
    return await resource
  } catch {
    return null
  }
}

export function userRunnerRequestLimit(path: string, polling: boolean): number {
  // Source-specific routes filter account-wide results in the UI. Keep their
  // polling window complete so unrelated recent jobs cannot hide a matching
  // job behind the initial page. This also refreshes already-loaded history;
  // the bounded 500-row payload is the deliberate cost of keeping those
  // filtered rows current while the page is open.
  if (path === "/jobs") return polling ? userRunnerPollingPageSize : userRunnerInitialPageSize
  return isUserJobsRoute(path) ? userRunnerHistoryWindow : userRunnerInitialPageSize
}

export function userRunnerRequestsPath(limit: number, offset: number): string {
  return `/user/runner_requests?limit=${limit}&offset=${offset}`
}

export function appRouteAccess(path: string, search = ""): AppRouteAccess {
  if (githubContextFromPath(path) && !githubContextFromPath(path, search)) return "not-found"
  if (path === "/" || isSiteDocumentPath(path)) return "public"
  if (isAdminRoute(path)) return "admin"
  if (isUserRoute(path)) return "user"
  return "not-found"
}

export function authRouteViewState(
  status: AuthSessionCheckStatus,
  authenticated: boolean,
): AuthRouteViewState {
  if (status === "checking") return "loading"
  if (status === "error") return "error"
  return authenticated ? "authenticated" : "sign-in"
}

export function signInURL(path: string, search = ""): string {
  const safePath = path.startsWith("/") && !path.startsWith("//") ? path : "/jobs"
  const safeSearch = search.startsWith("?") ? search : ""
  return `/auth/github/login?return_to=${encodeURIComponent(`${safePath}${safeSearch}`)}`
}

export function isUserJobsRoute(path: string): boolean {
  return (
    path === "/jobs" ||
    (path.endsWith("/jobs") && Boolean(githubContextFromPath(path))) ||
    /^\/github\/(pulls|runs)\/[^/]+\/[^/]+\/[^/]+\/jobs$/.test(path) ||
    /^\/github\/branches\/[^/]+\/[^/]+\/.+\/jobs$/.test(path) ||
    /^\/jobs\/(pulls|runs)\/[^/]+\/[^/]+\/\d+$/.test(path) ||
    /^\/jobs\/branches\/[^/]+\/[^/]+\/.+\/[^/]+$/.test(path) ||
    /^\/jobs\/manual\/[^/]+\/[^/]+\/[^/]+$/.test(path)
  )
}

export function isAccountSettingsRoute(path: string): boolean {
  return (
    path === "/settings" ||
    path === "/accounts" ||
    /^\/account\/(repositories|preferences|sandbox|sandbox-templates|sandbox-instances|runner-specs)$/.test(path) ||
    /^\/organizations\/[^/]+\/(repositories|preferences|sandbox|sandbox-templates|sandbox-instances|runner-specs|fork-sponsorship)$/.test(path)
  )
}

function isSandboxSettingsRoute(path: string): boolean {
  return (
    path === "/settings" ||
    path === "/accounts" ||
    /^\/account\/(preferences|sandbox|sandbox-templates|sandbox-instances|runner-specs)$/.test(path) ||
    /^\/organizations\/[^/]+\/(preferences|sandbox|sandbox-templates|sandbox-instances|runner-specs|fork-sponsorship)$/.test(path)
  )
}

function isAdminRoute(path: string): boolean {
  if (path === "/admin" || path === "/admin/") return true
  if (runnerRequestIdentifierFromAdminPath(path)) return true
  if (githubInstallationIDFromAdminPath(path)) return true
  const match = path.match(/^\/admin\/([^/]+)$/)
  return Boolean(match && adminSections.includes(match[1] as AdminSection))
}

function isUserRoute(path: string): boolean {
  return (
    isUserJobsRoute(path) ||
    /^\/jobs\/[^/]+$/.test(path) ||
    path === "/repositories" ||
    isDeploymentRoute(path) ||
    path === "/runner-specs" ||
    isAccountSettingsRoute(path)
  )
}

export function isDeploymentRoute(path: string): boolean {
  return path === "/deployments" || /^\/deployments\/[^/]+$/.test(path) || (/\/deployments(?:\/[^/]+)?$/.test(path) && Boolean(githubContextFromPath(path)))
}

export function deploymentIDFromPath(path: string): string | undefined {
  if (githubContextFromPath(path)) return path.match(/\/deployments\/([a-zA-Z0-9_-]+)$/)?.[1]
  if (path === "/deployments/new") return undefined
  const match = path.match(/^\/deployments\/([^/]+)$/)
  if (!match) return undefined
  try { return decodeURIComponent(match[1]) } catch { return match[1] }
}
