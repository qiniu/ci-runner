import { expect, test } from "@playwright/test"

test("admin selects multiple cache owners and replaces both keys together", async ({ page }) => {
  test.skip(Boolean(process.env.RUNNERD_UI_SMOKE_BASE_URL), "local fixture coverage only")
  await page.addInitScript(() => localStorage.setItem("runnerd:language", "en"))
  await page.route("**/auth/session", route => route.fulfill({ json: {
    authenticated: true, role: "admin", login: "fixture-admin", oauth_enabled: true,
  } }))
  const owners = [
    { github_account_id: 13, account_type: "user", account_login: "alice" },
    { github_account_id: 42, account_type: "organization", account_login: "example-org" },
  ]
  let saved = false
  let region = "cn-east-1"
  await page.route("**/admin/api/cache-service-default", route => {
    if (route.request().method() === "PUT") {
      const body = route.request().postDataJSON()
      expect(body).not.toHaveProperty("region")
      expect(body).not.toHaveProperty("endpoint")
      expect(body).toMatchObject({
        enabled: true, audience_mode: "selected", audiences: owners, bucket: "test-cache",
        confirm_region: false, access_key_id: "fixture-ak", secret_access_key: "fixture-sk",
      })
      saved = true
    }
    return route.fulfill({ json: {
      enabled: saved, configured: saved, revision: saved ? "v1" : "", confirmed_region: saved ? "cn-east-1" : "",
      region, endpoint: region ? "https://s3." + region + ".example.test" : "", bucket: saved ? "test-cache" : "", prefix: "", audience_mode: "selected",
      audiences: saved ? owners : null, available_accounts: [{ ...owners[0], github_account_id: 12 }, ...owners], unreadable: !saved,
    } })
  })
  await page.goto("/admin/cache_service")
  await expect(page.getByText("https://s3.cn-east-1.example.test")).toBeVisible()
  await expect(page.getByText(/Cannot read the saved configuration/)).toBeVisible()
  await expect(page.getByRole("button", { name: "Remove default configuration" })).toBeEnabled()
  await page.getByRole("switch").click()
  const save = page.getByRole("button", { name: "Save settings" })
  await expect(save).toBeDisabled()
  await page.getByPlaceholder("github-actions-cache").fill("test-cache")
  await page.getByLabel("Access Key ID").fill("fixture-ak")
  await page.getByLabel("Secret Access Key").fill("fixture-sk")
  await expect(save).toBeDisabled()
  const account = page.getByRole("combobox", { name: "GitHub account", exact: true })
  const add = page.getByRole("button", { name: "Add GitHub account" })
  await expect(account).toHaveAttribute("list", /.+/)
  await account.fill("alice")
  await account.press("Enter")
  await expect(page.getByText(/Multiple accounts share/)).toBeVisible()
  await expect(save).toBeDisabled()
  const suggestion = page.locator('datalist option[value$="GitHub ID 13"]')
  await account.fill(await suggestion.evaluate(option => (option as HTMLOptionElement).value))
  await add.click()
  await expect(account).toHaveValue("")
  await account.fill("@ALICE")
  await add.click()
  await expect(page.getByText(/Multiple accounts share/)).toBeVisible()
  await account.fill("@EXAMPLE-ORG")
  await account.press("Enter")
  await expect(account).toHaveValue("")
  await save.click()
  await expect(page.getByLabel("Access Key ID")).toHaveValue("")
  await expect(page.getByLabel("Secret Access Key")).toHaveValue("")
  for (const owner of owners) {
    await expect(page.getByRole("button", { name: "Remove " + owner.account_login })).toBeVisible()
  }
  region = "us-north-1"
  await page.getByRole("button", { name: "Refresh" }).click()
  const confirm = page.getByRole("checkbox", { name: /I confirm the bucket/ })
  await expect(confirm).toBeVisible()
  await expect(save).toBeDisabled()
  await confirm.check()
  await expect(save).toBeEnabled()
  region = ""
  await page.getByRole("button", { name: "Refresh" }).click()
  await expect(page.getByText(/No S3 mapping found/)).toBeVisible()
  await expect(save).toBeDisabled()
  await page.getByRole("button", { name: "Remove default configuration" }).click()
  await page.getByRole("dialog").getByRole("button", { name: "Cancel" }).click()
  await expect(page.getByRole("dialog")).toHaveCount(0)
})

for (const path of ["/account/preferences", "/organizations/acme/preferences"]) {
  test(`Cache S3 source follows overrides at ${path}`, async ({ page }) => {
    test.skip(Boolean(process.env.RUNNERD_UI_SMOKE_BASE_URL), "local fixture coverage only")
    await page.addInitScript(() => localStorage.setItem("runnerd:language", "en"))
    await page.route("**/auth/session", route => route.fulfill({ json: {
      authenticated: true, role: "user", login: "alice", oauth_enabled: true,
    } }))
    await page.route("**/sandbox/regions", route => route.fulfill({ json: [] }))
    let source = "admin_default"
    await page.route("**/user/**", route => {
      const url = new URL(route.request().url())
      if (url.pathname === "/user/onboarding/product-tour") {
        return route.fulfill({ json: { version: 1, status: "completed", tour_seen: true } })
      }
      if (url.pathname === "/user/github-app") {
        return route.fulfill({ json: { setup_url: "/github-app/setup", settings_manageability: true,
          installations: [{ id: 7, account_id: 1, installation_id: 987, account_login: "acme", account_type: "organization", manageable: true, repositories: [] }],
        } })
      }
      if (!url.pathname.startsWith("/user/preferences")) return route.fulfill({ status: 404 })
      if (url.pathname === "/user/preferences/cache") {
        expect(url.searchParams.get("installation_id")).toBe(path.includes("acme") ? "7" : null)
        source = route.request().method() === "PUT" ? "custom" : "admin_default"
      }
      return route.fulfill({ json: {
        sandbox: { mode: "custom", resolved_source: "admin_default", manageable: true, api_url: "", api_key: { configured: false } },
        cache: { resolved_source: source, configured: source === "custom", region: "cn-east-1", endpoint: "https://s3.example.test",
          bucket: source === "custom" ? "own-cache" : undefined },
      } })
    })
    await page.goto(path)
    const form = page.locator("form").filter({ has: page.locator("#cache-bucket") })
    const badge = form.getByText("Using platform default", { exact: true })
    const remove = form.getByRole("button", { name: "Remove", exact: true })
    await expect(badge).toBeVisible()
    await expect(remove).toHaveCount(0)
    await form.locator("#cache-bucket").fill("own-cache")
    await form.locator("#cache-ak").fill("fixture-ak")
    await form.locator("#cache-sk").fill("fixture-sk")
    await form.getByRole("button", { name: "Save Cache S3" }).click()
    await expect(form.getByText("Configured", { exact: true })).toBeVisible()
    await remove.click()
    await expect(badge).toBeVisible()
    await expect(form.locator("#cache-bucket")).toHaveValue("")
    if (path === "/account/preferences") {
      source = "installation"
      await page.reload()
      await expect(form.getByText("Using GitHub App installation settings")).toBeVisible()
      await expect(remove).toHaveCount(0)
    }
    source = "region_mismatch"
    await page.reload()
    await expect(form.getByText("Region mismatch", { exact: true })).toBeVisible()
    source = "none"
    await page.reload()
    await expect(form.getByText("Not configured", { exact: true })).toBeVisible()
  })
}

test("Sandbox uses the same GitHub account input and accepts a new login", async ({ page }) => {
  test.skip(Boolean(process.env.RUNNERD_UI_SMOKE_BASE_URL), "local fixture coverage only")
  await page.addInitScript(() => localStorage.setItem("runnerd:language", "en"))
  await page.route("**/auth/session", route => route.fulfill({ json: {
    authenticated: true, role: "admin", login: "fixture-admin", oauth_enabled: true,
  } }))
  await page.route("**/sandbox/regions", route => route.fulfill({ json: [] }))
  await page.route("**/admin/api/sandbox-service-default**", route => {
    const added = route.request().method() === "POST"
    if (added) expect(route.request().postDataJSON()).toEqual({ account_login: "new-org" })
    return route.fulfill({ json: {
      enabled: false, configured: false, audience_mode: "selected", available_accounts: [],
      audiences: added ? [{ id: 1, github_account_id: 42, account_type: "organization", account_login: "new-org" }] : [],
      api_url: "", api_key: { configured: false },
    } })
  })
  await page.goto("/admin/sandbox_service")
  const account = page.getByRole("combobox", { name: "GitHub account", exact: true })
  await expect(account).toHaveAttribute("list", /.+/)
  await account.fill("@new-org")
  await account.press("Enter")
  await expect(page.getByRole("button", { name: "Remove new-org" })).toBeVisible()
  await expect(account).toHaveValue("")
})

test("repository cache status follows the selected owner without per-repository requests", async ({ page }) => {
  test.skip(Boolean(process.env.RUNNERD_UI_SMOKE_BASE_URL), "local fixture coverage only")
  await page.addInitScript(() => localStorage.setItem("runnerd:language", "en"))
  await page.route("**/auth/session", route => route.fulfill({ json: {
    authenticated: true, role: "user", login: "alice", oauth_enabled: true,
  } }))
  const requests: string[] = []
  await page.route("**/user/**", route => {
    const url = new URL(route.request().url())
    if (url.pathname === "/user/onboarding/product-tour") return route.fulfill({ json: { version: 1, status: "completed", tour_seen: true } })
    if (url.pathname === "/user/github-app") return route.fulfill({ json: {
      settings_manageability: true, installations: [
        { id: 1, installation_id: 101, account_login: "alice", account_type: "user", manageable: true, repositories: [] },
        { id: 2, installation_id: 102, account_login: "acme", account_type: "organization", manageable: false, repositories: [] },
      ],
    } })
    if (url.pathname === "/user/preferences") {
      expect(url.searchParams.get("view")).toBe("readiness")
      const id = url.searchParams.get("installation_id")
      requests.push(id ?? "account")
      return route.fulfill({ json: {
        sandbox: { manageable: !id, resolved_source: "custom" },
        cache: { resolved_source: id ? "region_mismatch" : "admin_default" },
      } })
    }
    if (url.pathname.endsWith("/repositories")) {
      const owner = url.pathname.includes("/2/") ? "acme" : "alice"
      return route.fulfill({ json: { repositories: [owner + "/one", owner + "/two"] } })
    }
    return route.fulfill({ status: 404 })
  })
  await page.goto("/repositories")
  await expect(page.getByText("Platform default", { exact: true })).toBeVisible()
  const settings = page.getByRole("link", { name: "Cache settings" })
  await expect(settings).toHaveAttribute("href", "/account/preferences")
  await page.getByRole("button", { name: /acme/ }).click()
  await expect(page.getByText("Region mismatch", { exact: true })).toBeVisible()
  await expect(page.getByText("Ready", { exact: true })).toBeVisible()
  await expect(settings).toHaveCount(0)
  await expect(page.getByText("Platform default", { exact: true })).toHaveCount(0)
  expect(requests).toEqual(["account", "2"])
})

test("a late cache save cannot replace repository readiness", async ({ page }) => {
  test.skip(Boolean(process.env.RUNNERD_UI_SMOKE_BASE_URL), "local fixture coverage only")
  await page.addInitScript(() => localStorage.setItem("runnerd:language", "en"))
  await page.route("**/auth/session", route => route.fulfill({ json: {
    authenticated: true, role: "user", login: "alice", oauth_enabled: true,
  } }))
  await page.route("**/sandbox/regions", route => route.fulfill({ json: [] }))
  let releaseSave!: () => void
  const gate = new Promise<void>(resolve => { releaseSave = resolve })
  const sandbox = { manageable: true, resolved_source: "custom", mode: "custom", api_url: "", api_key: { configured: true } }
  await page.route("**/user/**", async route => {
    const url = new URL(route.request().url())
    if (url.pathname === "/user/onboarding/product-tour") return route.fulfill({ json: { version: 1, status: "completed", tour_seen: true } })
    if (url.pathname === "/user/github-app") return route.fulfill({ json: {
      settings_manageability: true, installations: [
        { id: 1, installation_id: 101, account_login: "alice", account_type: "user", manageable: true, repositories: [] },
      ],
    } })
    if (url.pathname === "/user/preferences/cache") {
      await gate
      return route.fulfill({ json: { sandbox, cache: { configured: true, resolved_source: "custom", bucket: "saved-cache" } } })
    }
    if (url.pathname === "/user/preferences") {
      if (url.searchParams.has("view")) return route.fulfill({ json: { sandbox, cache: { resolved_source: "custom" } } })
      return route.fulfill({ json: { sandbox, cache: { configured: false, region: "us-north-1", endpoint: "https://s3.test" } } })
    }
    if (url.pathname.endsWith("/repositories")) return route.fulfill({ json: { repositories: ["alice/one"] } })
    return route.fulfill({ status: 404 })
  })
  try {
    await page.goto("/account/preferences")
    await page.locator("#cache-bucket").fill("saved-cache")
    await page.locator("#cache-ak").fill("fixture-ak")
    await page.locator("#cache-sk").fill("fixture-sk")
    const started = page.waitForRequest("**/user/preferences/cache")
    await page.getByRole("button", { name: "Save Cache S3" }).click()
    await started
    await page.getByRole("link", { name: "Repositories", exact: true }).click()
    const status = page.getByText("Custom", { exact: true })
    await expect(status).toBeVisible()
    const finished = page.waitForResponse("**/user/preferences/cache")
    releaseSave()
    await (await finished).finished()
    await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))))
    await expect(status).toBeVisible()
    await expect(page.getByRole("link", { name: "Cache settings" })).toBeVisible()
  } finally {
    releaseSave()
  }
})
