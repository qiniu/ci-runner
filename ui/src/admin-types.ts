export type RunnerStatus = "queued" | "creating" | "running" | "stopping" | "completed" | "failed"
export type RunnerDisplayStatus = RunnerStatus | "unmatched"
export const runnerDisplayStatuses = ["queued", "creating", "running", "stopping", "completed", "unmatched", "failed"] as const satisfies readonly RunnerDisplayStatus[]

export type RunnerState = {
  id: string
  version?: number
  status: RunnerStatus
  repository_full_name?: string
  requested_labels?: string[]
  runner_spec_name?: string
  runner_group?: string
  runner_name: string
  sandbox_id?: string
  sandbox_config_source?: string
  sandbox_region?: string
  resolved_template_id?: string
  template_version?: string
  runner_version?: string
  effective_runner_version?: string
  process_pid?: number
  workflow_job_id?: number
  workflow_run_id?: number
  workflow_name?: string
  workflow_run_attempt?: number
  head_branch?: string
  head_sha?: string
  github_job_url?: string
  github_job_name?: string
  github_job_status?: string
  github_job_conclusion?: string
  github_job_runner_name?: string
  github_job_observed_at?: string
  pull_request_number?: number
  assigned_job_id?: number
  assigned_job_name?: string
  termination_source?: string
  runner_exit_code?: number
  error?: string
  failure_stage?: string
  failure_reason?: string
  last_error_code?: string
  last_error_message?: string
  last_error_retryable?: boolean
  retry_count?: number
  updated_at: string
  created_at: string
  running_at?: string
  stopping_at?: string
  next_retry_at?: string
  completed_at?: string
  failed_at?: string
}

export type RunnerRequestMetrics = {
  queued: number
  creating: number
  running: number
  stopping: number
  completed: number
  failed: number
  unmatched: number
  runner_specs: number
}

export type RunnerJobGroup = {
  key: string
  group: "pull_request" | "branch" | "workflow_run" | "manual" | "repository"
  repository: string
  title: string
  subtitle: string
  updated_at: string
  jobs: RunnerState[]
  current_jobs: RunnerState[]
  previous_jobs: RunnerState[]
  workflow_run_ids: number[]
  head_sha?: string
  head_branch?: string
  pull_request_number?: number
  pull_request_title?: string
  pull_request_title_error?: string
}

export type RunnerSpec = {
  template_source: "public" | "private"
  published: boolean

  name: string
  labels: string[]
  required_labels: string[]
  template_id: string
  default_template_name?: string
  managed_by?: string
  catalog_revision?: number
  runner_group?: string
  max_concurrency: number
  min_idle: number
  priority: number
  enabled: boolean
  created_at: string
  updated_at: string
}

export type RunnerSpecMatch = {
  repository_full_name: string
  labels: string[]
  runner_spec?: RunnerSpec
  reason?: string
}

export type UserRunnerSpec = {
  name: string
  published?: boolean
  source: "platform_public" | "platform_custom" | "scoped_custom" | string
  workflow_labels: string[]
  template_id?: string
  default_template_name?: string
  runner_group?: string
  enabled: boolean
  max_concurrency: number
  overrides_global: boolean
  updated_at: string
}

export type UserRunnerSpecList = {
  scope_type: string
  scope_id: number
  sandbox_source: string
  sandbox_region?: string
  items: UserRunnerSpec[]
}

export type DiagnosticsSummary = {
  pprof: Array<{ address: string; address_file: string; dump_script: string }>
  state: { backend: string; database: string }
  github: { auth_mode: string; installation_id?: number; api_base_url: string }
}

export type RunnerDiagnosticEvent = {
  id: number
  event_type: "control_log" | "stdout_log" | "stderr_log" | string
  stage?: string
  message: string
  created_at: string
}

export type RunnerEventPage = {
  events: RunnerDiagnosticEvent[]
  has_more: boolean
}

export type RunnerDiagnosticFinding = {
  code: string
  severity: "critical" | "warning" | "ok" | string
  detail?: string
}

export type RunnerRequestDiagnosis = {
  creation_attempt_id?: string
  unknown_creation_resolution_available?: boolean
  state: RunnerState
  github_job: {
    lookup_status: "ok" | "retained" | "unavailable" | "not_applicable" | string
    source?: "live" | "retained" | string
    id?: number
    name?: string
    status?: string
    conclusion?: string
    runner_name?: string
    observed_at?: string
  }
  findings: RunnerDiagnosticFinding[]
  events: RunnerDiagnosticEvent[]
  events_truncated: boolean
}

export type NetworkDiagnosticTarget = "github_api" | "ubuntu_archive" | "llvm_apt"

export type NetworkDiagnosticResult = {
  target: NetworkDiagnosticTarget
  host: string
  dns_addresses: string[]
  connected_ip?: string
  http_status?: number
  exit_code: number
  timings_ms: {
    dns_ms: number
    connect_ms: number
    tls_ms: number
    first_byte_ms: number
    total_ms: number
  }
  error?: string
  observed_at: string
}

export type AuditEvent = {
  id: number
  actor: string
  action: string
  resource_type: string
  resource_id: string
  payload_json?: string
  created_at: string
}

export type AuthSession = {
  authenticated: boolean
  oauth_enabled: boolean
  login?: string
  role?: string
  avatar_url?: string
  expires_at?: string
}

export type AccountRole = "admin" | "user"

export type AdminOAuthIdentity = {
  id: number
  account_id: number
  oauth_provider: string
  oauth_subject: string
  oauth_login: string
  created_at: string
  updated_at: string
}

export type AdminAccount = {
  id: number
  role: AccountRole
  created_at: string
  updated_at: string
  oauth_identities: AdminOAuthIdentity[]
}

export type AdminAccountStats = {
  total_accounts: number
  admin_accounts: number
  user_accounts: number
  oauth_identities: number
}

export type AdminAccountsResponse = {
  accounts: AdminAccount[]
  current_account_id: number
  stats: AdminAccountStats
  total: number
  limit: number
  offset: number
}

export type AdminGitHubInstallation = {
  id: number
  account_id: number
  account_type: string
  account_login: string
  account_name?: string
  account_avatar?: string
}

export type AdminGitHubInstallationsResponse = {
  installations: AdminGitHubInstallation[]
}

export type AdminGitHubInstallationDetail = {
  installation: AdminGitHubInstallation
  repositories: string[]
}

export type GitHubInstallation = {
  id: number
  account_id: number
  installation_id: number
  account_login?: string
	account_type?: string
  account_name?: string
  account_avatar?: string
  manageable?: boolean
  repositories: string[]
  created_at: string
  updated_at: string
}

export type ForkSponsorshipMode = "approval_required" | "write_permission" | "organization_member"

export type ForkSponsorshipRepository = {
  id: number
  name: string
  full_name: string
}

export type ForkSponsorshipApproval = {
  sponsor_installation_id: number
  source_repository_id: number
  fork_repository_id: number
  fork_repository_full_name: string
  fork_owner_id: number
  fork_owner_login: string
  created_at: string
  updated_at: string
}

export type ForkSponsorshipPolicy = {
  sponsor_installation_id: number
  source_repository_id: number
  source_repository_full_name: string
  mode: ForkSponsorshipMode
  enabled: boolean
  max_concurrency: number
  approvals: ForkSponsorshipApproval[]
  created_at: string
  updated_at: string
}

export type GitHubAppConfig = {
  app_slug?: string
  install_url?: string
  setup_url: string
  settings_manageability?: boolean
  installations: GitHubInstallation[]
}

export type UserPreferences = {
  cache: {
    resolved_source?: "custom" | "installation" | "account" | "unavailable" | "admin_default" | "region_mismatch" | "none"
    configured: boolean
    region?: string
    bucket?: string
    prefix?: string
    endpoint?: string
    updated_at?: string
  }
  sandbox: {
    mode: "custom" | "inherit"
    resolved_source: "custom" | "inherited" | "admin_default" | "none"
    api_url: string
    manageable?: boolean
    inherited?: boolean
    source_account_id?: number
    source_account_login?: string
    source_is_current_account?: boolean
    source_available?: boolean
    api_key: {
      configured: boolean
      updated_at?: string
    }
  }
}

export type ProductTourOnboarding = {
  version: 1
  status: "pending" | "completed" | "skipped"
  tour_seen: boolean
}

export type SandboxServiceDefault = {
  enabled: boolean
  configured: boolean
  audience_mode: "all" | "selected"
  audiences: SandboxServiceDefaultAudience[]
  available_accounts: SandboxAudienceAccount[]
  api_url: string
  api_key: {
    configured: boolean
    updated_at?: string
  }
}

export type SandboxAudienceAccount = {
  github_account_id: number
  account_type: "user" | "organization"
  account_login: string
  account_name?: string
  account_avatar?: string
}

export type SandboxServiceDefaultAudience = SandboxAudienceAccount & {
  id: number
  created_at?: string
  updated_at?: string
}

export type AuthorizedRepositories = {
  installation_id: number
  repositories: string[]
}

export type SyncedGitHubInstallations = {
  installations: GitHubInstallation[]
}

export type Metric = {
  id: string
  label: string
  value: number
  description: string
}

export type SandboxTemplate = {
  template_id: string
  aliases: string[]
  build_status: string
  cpu_count: number
  memory_mb: number
  disk_size_mb: number
  public: boolean
  spawn_count: number
  updated_at: string
}

export type PublicRunnerTemplate = {
  default_template_name: string
  runner_spec_names: string[]
  workflow_labels: string[][]
}

export type SandboxInstance = {
  sandbox_id: string
  template_id: string
  alias?: string
  state: string
  cpu_count: number
  memory_mb: number
  disk_size_mb: number
  started_at: string
  expires_at: string
}

export const activeStatuses = new Set<RunnerStatus>(["queued", "creating", "running", "stopping"])
export const logNames = ["control.log", "stdout.log", "stderr.log"] as const
export const adminSections = [
  "reports",
  "overview",
  "accounts",
  "github_accounts",
  "runner_requests",
  "runner_specs",
  "sandbox_service",
  "cache_service",
  "match",
  "audit",
  "diagnostics",
] as const

export type AdminSection = (typeof adminSections)[number]

export function adminSectionPath(section: AdminSection): string {
  return section === "overview" ? "/admin/" : `/admin/${section}`
}

export function runnerRequestIdentifierFromAdminPath(path: string): string {
  const match = path.match(/^\/admin\/runner_requests\/([^/]+)$/)
  if (!match) return ""
  try {
    const identifier = decodeURIComponent(match[1])
    return identifier.trim() && !identifier.includes("/") ? identifier : ""
  } catch {
    return ""
  }
}

export function githubInstallationIDFromAdminPath(path: string): number {
  const match = path.match(/^\/admin\/github_accounts\/([1-9]\d*)$/)
  if (!match) return 0
  const installationID = Number(match[1])
  return Number.isSafeInteger(installationID) ? installationID : 0
}

export function sectionFromPath(): AdminSection {
  if (runnerRequestIdentifierFromAdminPath(window.location.pathname)) return "runner_requests"
  if (githubInstallationIDFromAdminPath(window.location.pathname)) return "github_accounts"
  const slug = window.location.pathname.replace(/^\/admin\/?/, "") || "overview"
  return adminSections.includes(slug as AdminSection) ? (slug as AdminSection) : "overview"
}
