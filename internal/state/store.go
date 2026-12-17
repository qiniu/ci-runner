package state

import (
	"context"
	"errors"
	"time"
)

const (
	StatusQueued    = "queued"
	StatusCreating  = "creating"
	StatusRunning   = "running"
	StatusStopping  = "stopping"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
)

const (
	DeploymentStatusQueued    = "queued"
	DeploymentStatusPlanning  = "planning"
	DeploymentStatusCreating  = "creating"
	DeploymentStatusRunning   = "running"
	DeploymentStatusStopping  = "stopping"
	DeploymentStatusCompleted = "completed"
	DeploymentStatusExpired   = "expired"
	DeploymentStatusFailed    = "failed"
)

const (
	TerminationSourceProcessExit        = "process_exit"
	TerminationSourceWorkflowJobWebhook = "workflow_job_webhook"
	TerminationSourceManualStop         = "manual_stop"
	TerminationSourceRecoveryCleanup    = "recovery_cleanup"
	TerminationSourceFailureCleanup     = "failure_cleanup"
	TerminationSourceIdleCleanup        = "idle_cleanup"
)

const (
	BackendSQLite   = "sqlite"
	BackendPostgres = "postgres"
	BackendMySQL    = "mysql"
)

var (
	ErrConflict                            = errors.New("state conflict")
	ErrNotFound                            = errors.New("state record not found")
	ErrRetryNotAllowed                     = errors.New("retry not allowed for current state")
	ErrDeploymentQuotaExceeded             = errors.New("deployment scope concurrency limit exceeded")
	ErrSandboxServiceDefaultAPIKeyRequired = errors.New("sandbox service default api key is required")
	ErrCacheServiceNotConfigured           = errors.New("cache service not configured")
	ErrAuditEventPersistence               = errors.New("audit event persistence failed")
	ErrRunnerProfileNameConflict           = errors.New("runner profile name conflicts with enabled global profile")
	ErrRunnerProfileLabelsConflict         = errors.New("runner profile labels conflict")
)

type RunnerRequest struct {
	ID                              string    `json:"id"`
	Source                          string    `json:"source"`
	JobID                           int64     `json:"job_id,omitempty"`
	PullRequestNumber               int64     `json:"pull_request_number,omitempty"`
	GitHubInstallationID            int64     `json:"github_installation_id,omitempty"`
	RepositoryFullName              string    `json:"repository_full_name,omitempty"`
	RequestedLabels                 []string  `json:"requested_labels,omitempty"`
	Labels                          []string  `json:"labels"`
	ProfileName                     string    `json:"runner_spec_name,omitempty"`
	ProfileSource                   string    `json:"runner_spec_source,omitempty"`
	ProfileScopeType                string    `json:"runner_spec_scope_type,omitempty"`
	ProfileScopeID                  int64     `json:"runner_spec_scope_id,omitempty"`
	RunnerGroup                     string    `json:"runner_group,omitempty"`
	RunnerName                      string    `json:"runner_name"`
	SandboxAPIURL                   string    `json:"-"`
	SandboxAPIKeyEncrypted          string    `json:"-"`
	SandboxConfigSource             string    `json:"sandbox_config_source,omitempty"`
	SponsorInstallationID           int64     `json:"sponsor_installation_id,omitempty"`
	SponsorSourceRepositoryID       int64     `json:"sponsor_source_repository_id,omitempty"`
	SponsorSourceRepositoryFullName string    `json:"sponsor_source_repository_full_name,omitempty"`
	SponsorAuthorizationReason      string    `json:"sponsor_authorization_reason,omitempty"`
	CreatedAt                       time.Time `json:"created_at"`
}

// Deployment is the durable control-plane record for one temporary service.
// Source identity and the normalized execution Spec are immutable after create;
// lifecycle and provider fields are updated with optimistic version checks.
type Deployment struct {
	CreateRequestHash          string    `json:"-"` // Immutable admission identity, independent of provider expiry and revisions.
	ExecutionAccountID         int64     `json:"-"` // Current revision actor; zero uses the historical creator.
	RevisionNumber             int64     `json:"revision_number"`
	ID                         string    `json:"id"`
	AccountID                  int64     `json:"account_id"`
	ScopeType                  string    `json:"scope_type"`
	ScopeID                    int64     `json:"scope_id"`
	GitHubInstallationID       int64     `json:"github_installation_id"`
	RepositoryID               int64     `json:"repository_id"`
	RepositoryFullName         string    `json:"repository_full_name"`
	Ref                        string    `json:"ref,omitempty"`
	CommitSHA                  string    `json:"commit_sha"`
	ConfigPath                 string    `json:"config_path"`
	SnapshotVersion            int       `json:"snapshot_version"`
	SpecHash                   string    `json:"spec_hash"`
	SpecJSONEncrypted          string    `json:"-"`
	Status                     string    `json:"status"`
	SandboxID                  string    `json:"sandbox_id,omitempty"`
	Attempt                    int64     `json:"-"`
	RuntimeID                  string    `json:"-"`
	ProcessID                  string    `json:"-"`
	ProcessTag                 string    `json:"-"`
	SandboxAPIURL              string    `json:"-"`
	SandboxAPIKeyEncrypted     string    `json:"-"`
	SandboxConfigSource        string    `json:"sandbox_config_source,omitempty"`
	SandboxRegion              string    `json:"sandbox_region,omitempty"`
	DeploymentTemplateID       string    `json:"-"`
	DeploymentTemplateName     string    `json:"-"`
	DeploymentTemplateCPU      int32     `json:"-"`
	DeploymentTemplateMemoryMB int32     `json:"-"`
	DeploymentTemplateDiskMB   int32     `json:"-"`
	Endpoint                   string    `json:"endpoint,omitempty"`
	FailureStage               string    `json:"failure_stage,omitempty"`
	FailureReason              string    `json:"failure_reason,omitempty"`
	Error                      string    `json:"error,omitempty"`
	ExpiresAt                  time.Time `json:"expires_at"`
	CreatedAt                  time.Time `json:"created_at"`
	PlanningAt                 time.Time `json:"planning_at,omitempty"`
	CreatingAt                 time.Time `json:"creating_at,omitempty"`
	RunningAt                  time.Time `json:"running_at,omitempty"`
	StoppingAt                 time.Time `json:"stopping_at,omitempty"`
	CompletedAt                time.Time `json:"completed_at,omitempty"`
	FailedAt                   time.Time `json:"failed_at,omitempty"`
	UpdatedAt                  time.Time `json:"updated_at"`
	Version                    int64     `json:"version"`

	ContextRevision          *DeploymentRevision `json:"-"`
	SourceRepositoryID       int64               `json:"source_repository_id,omitempty"`
	SourceRepositoryFullName string              `json:"source_repository_full_name,omitempty"`
	SourceRef                string              `json:"source_ref,omitempty"`
	PullRequestTitle         string              `json:"pull_request_title,omitempty"`
}

// DeploymentRevision preserves one immutable source/plan and its execution history.
// Only the current revision can advance; completed revisions are never reused.
type DeploymentRevision struct {
	Deployment
	RevisionID string `json:"revision_id"`
}

// DeploymentListOptions controls account-scoped deployment pagination.
type DeploymentListOptions struct {
	RepositoryFullName string
	Ref                string
	CommitSHA          string
	Status             string
	Limit              int
	Offset             int
}

// DeploymentStatusCounts covers all authorized source matches before status filtering or pagination.
type DeploymentStatusCounts struct {
	All        int64 `json:"all"`
	Running    int64 `json:"running"`
	Processing int64 `json:"processing"`
	Stopped    int64 `json:"stopped"`
	Failed     int64 `json:"failed"`
}

// DeploymentNavigationItem contains only the local fields needed to navigate to a deployment.
type DeploymentNavigationItem struct {
	ID                 string    `json:"id"`
	RepositoryFullName string    `json:"repository_full_name"`
	Ref                string    `json:"ref"`
	PullRequestTitle   string    `json:"pull_request_title,omitempty"`
	CommitSHA          string    `json:"commit_sha"`
	Status             string    `json:"status"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// DeploymentRepository groups retained history independently of deployment-list pagination.
type DeploymentRepository struct {
	RepositoryFullName string                     `json:"repository_full_name"`
	Total              int64                      `json:"total"`
	ActiveCount        int64                      `json:"active_count"`
	ActiveDeployments  []DeploymentNavigationItem `json:"active_deployments" gorm:"-"`
}

// DeploymentEvent is bounded, credential-free lifecycle evidence for one deployment.
type DeploymentEvent struct {
	WorkToken      string    `json:"-"` // Worker events require a live lease for the current attempt.
	RevisionNumber int64     `json:"revision_number"`
	ID             int64     `json:"id"`
	DeploymentID   string    `json:"deployment_id"`
	Attempt        int64     `json:"attempt,omitempty"`
	EventType      string    `json:"event_type"`
	Stage          string    `json:"stage,omitempty"`
	Stream         string    `json:"stream,omitempty"`
	Message        string    `json:"message,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

type RunnerCleanupStep string

const (
	CleanupSandbox RunnerCleanupStep = "cleanup_sandbox_done"
	CleanupGitHub  RunnerCleanupStep = "cleanup_github_done"
)

// An empty JIT state also covers registrations made by older versions.
const (
	JITUnsent     = "unsent"
	JITDispatched = "dispatched"
	JITRejected   = "rejected"
)

type RunnerState struct {
	ID                              string           `json:"id"`
	Status                          string           `json:"status"`
	GitHubInstallationID            int64            `json:"github_installation_id,omitempty"`
	RepositoryFullName              string           `json:"repository_full_name,omitempty"`
	RequestedLabels                 []string         `json:"requested_labels,omitempty"`
	ProfileName                     string           `json:"runner_spec_name,omitempty"`
	ProfileSource                   string           `json:"runner_spec_source,omitempty"`
	ProfileScopeType                string           `json:"runner_spec_scope_type,omitempty"`
	ProfileScopeID                  int64            `json:"runner_spec_scope_id,omitempty"`
	RunnerGroup                     string           `json:"runner_group,omitempty"`
	RunnerName                      string           `json:"runner_name"`
	SandboxID                       string           `json:"sandbox_id,omitempty"`
	SandboxAPIURL                   string           `json:"-"`
	SandboxAPIKeyEncrypted          string           `json:"-"`
	SandboxConfigSource             string           `json:"sandbox_config_source,omitempty"`
	SponsorInstallationID           int64            `json:"sponsor_installation_id,omitempty"`
	SponsorSourceRepositoryID       int64            `json:"sponsor_source_repository_id,omitempty"`
	SponsorSourceRepositoryFullName string           `json:"sponsor_source_repository_full_name,omitempty"`
	SponsorAuthorizationReason      string           `json:"sponsor_authorization_reason,omitempty"`
	SandboxRegion                   string           `json:"sandbox_region,omitempty"`
	ResolvedTemplateID              string           `json:"resolved_template_id,omitempty"`
	TemplateVersion                 string           `json:"template_version,omitempty"`
	RunnerVersion                   string           `json:"runner_version,omitempty"`
	EffectiveRunnerVersion          string           `json:"effective_runner_version,omitempty"`
	ProcessPID                      uint32           `json:"process_pid,omitempty"`
	WorkflowJobID                   int64            `json:"workflow_job_id,omitempty"`
	WorkflowRunID                   int64            `json:"workflow_run_id,omitempty"`
	WorkflowName                    string           `json:"workflow_name,omitempty"`
	WorkflowRunAttempt              int64            `json:"workflow_run_attempt,omitempty"`
	HeadBranch                      string           `json:"head_branch,omitempty"`
	HeadSHA                         string           `json:"head_sha,omitempty"`
	GitHubJobURL                    string           `json:"github_job_url,omitempty"`
	GitHubJobName                   string           `json:"github_job_name,omitempty"`
	GitHubJobStatus                 string           `json:"github_job_status,omitempty"`
	GitHubJobConclusion             string           `json:"github_job_conclusion,omitempty"`
	GitHubJobRunnerName             string           `json:"github_job_runner_name,omitempty"`
	GitHubJobTiming                 *JobTimeEvidence `json:"-"`
	GitHubJobObservedAt             time.Time        `json:"github_job_observed_at,omitempty"`
	PullRequestNumber               int64            `json:"pull_request_number,omitempty"`
	AssignedJobID                   int64            `json:"assigned_job_id,omitempty"`
	AssignedJobName                 string           `json:"assigned_job_name,omitempty"`
	TerminationSource               string           `json:"termination_source,omitempty"`
	RunnerExitCode                  *int             `json:"runner_exit_code,omitempty"`
	Error                           string           `json:"error,omitempty"`
	FailureStage                    string           `json:"failure_stage,omitempty"`
	FailureReason                   string           `json:"failure_reason,omitempty"`
	LastErrorCode                   string           `json:"last_error_code,omitempty"`
	LastErrorMessage                string           `json:"last_error_message,omitempty"`
	LastErrorRetryable              bool             `json:"last_error_retryable,omitempty"`
	RetryCount                      int              `json:"retry_count,omitempty"`
	UpdatedAt                       time.Time        `json:"updated_at"`
	CreatedAt                       time.Time        `json:"created_at"`
	ProvisionAttemptID              string           `json:"-"`
	WatchToken                      string           `json:"-"`
	JITRegistrationState            string           `json:"-"`
	SandboxCreateDispatched         bool             `json:"-"`
	ManualStopRequested             bool             `json:"-"`
	CleanupSandboxDone              bool             `json:"-"`
	CleanupGitHubDone               bool             `json:"-"`
	CleanupGitHubRunnerID           int64            `json:"-"`
	LastAttemptAt                   time.Time        `json:"last_attempt_at,omitempty"`
	NextRetryAt                     time.Time        `json:"next_retry_at,omitempty"`
	queueRetry                      *queuedRetry
	CreatingAt                      time.Time `json:"creating_at,omitempty"`
	RunningAt                       time.Time `json:"running_at,omitempty"`
	StoppingAt                      time.Time `json:"stopping_at,omitempty"`
	CompletedAt                     time.Time `json:"completed_at,omitempty"`
	FailedAt                        time.Time `json:"failed_at,omitempty"`
	LeaseOwner                      string    `json:"lease_owner,omitempty"`
	LeaseExpiresAt                  time.Time `json:"lease_expires_at,omitempty"`
	Version                         int64     `json:"version"`
}

type queuedRetry struct {
	version int64
	delay   time.Duration
}

// ScheduleQueuedRetry makes a queued-state write at this version derive its deadline from
// the database clock. A state read from storage retains its absolute deadline
// across unrelated writes, including writes after a process restart.
func (st *RunnerState) ScheduleQueuedRetry(delay time.Duration) {
	st.NextRetryAt = time.Time{}
	st.queueRetry = &queuedRetry{version: st.Version, delay: delay}
}

// RunnerRequestListOptions controls admin Runner request filtering and pagination.
type RunnerRequestListOptions struct {
	RepositoryFullName string
	ProfileName        string
	DisplayStatus      string
	Limit              int
	Offset             int
}

// RunnerRequestCursor identifies the last item in a newest-first request page.
// queued_at is immutable for a request and id breaks ties between requests
// created at the same instant.
type RunnerRequestCursor struct {
	QueuedAt time.Time
	ID       string
}

type RunnerRequestMetrics struct {
	Queued      int64 `json:"queued"`
	Creating    int64 `json:"creating"`
	Running     int64 `json:"running"`
	Stopping    int64 `json:"stopping"`
	Completed   int64 `json:"completed"`
	Failed      int64 `json:"failed"`
	Unmatched   int64 `json:"unmatched"`
	RunnerSpecs int64 `json:"runner_specs"`
}

// RunnerRequestRepositoryListOptions controls repository option search.
type RunnerRequestRepositoryListOptions struct {
	Query string
	Limit int
}

// RunnerEvent is a bounded, read-only lifecycle or process log event attached
// to a runner request. PayloadJSON stays private because diagnostics only need
// the operator-safe event metadata and message.
type RunnerEvent struct {
	ID        int64     `json:"id"`
	EventType string    `json:"event_type"`
	Stage     string    `json:"stage,omitempty"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

type RunnerProfile struct {
	TemplateSource string `json:"template_source"`
	Published      bool   `json:"published"`

	Name                string    `json:"name"`
	Labels              []string  `json:"labels"`
	RequiredLabels      []string  `json:"required_labels"`
	TemplateID          string    `json:"template_id"`
	DefaultTemplateName string    `json:"default_template_name,omitempty"`
	RunnerGroup         string    `json:"runner_group,omitempty"`
	MaxConcurrency      int       `json:"max_concurrency"`
	MinIdle             int       `json:"min_idle"`
	Priority            int       `json:"priority"`
	Enabled             bool      `json:"enabled"`
	ManagedBy           string    `json:"managed_by,omitempty"`
	CatalogRevision     int       `json:"catalog_revision,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type ProfileMatch struct {
	RepositoryFullName string         `json:"repository_full_name"`
	Labels             []string       `json:"labels"`
	Profile            *RunnerProfile `json:"runner_spec,omitempty"`
	Source             string         `json:"runner_spec_source,omitempty"`
	ScopeType          string         `json:"runner_spec_scope_type,omitempty"`
	ScopeID            int64          `json:"runner_spec_scope_id,omitempty"`
	Reason             string         `json:"reason,omitempty"`
}

type RunnerProfileScope struct {
	Type string `json:"scope_type"`
	ID   int64  `json:"scope_id"`
}

type ScopedRunnerProfile struct {
	ScopeType      string    `json:"scope_type"`
	ScopeID        int64     `json:"scope_id"`
	Name           string    `json:"name"`
	WorkflowLabels []string  `json:"workflow_labels"`
	LabelKey       string    `json:"-"`
	TemplateID     string    `json:"template_id,omitempty"`
	RunnerGroup    string    `json:"runner_group,omitempty"`
	MaxConcurrency int       `json:"max_concurrency"`
	Enabled        bool      `json:"enabled"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type EffectiveRunnerProfile struct {
	Source          string        `json:"source"`
	ScopeType       string        `json:"scope_type,omitempty"`
	ScopeID         int64         `json:"scope_id,omitempty"`
	Profile         RunnerProfile `json:"-"`
	WorkflowLabels  []string      `json:"workflow_labels"`
	OverridesGlobal bool          `json:"overrides_global"`
}

type AuditEvent struct {
	ID           int64     `json:"id"`
	Actor        string    `json:"actor"`
	Action       string    `json:"action"`
	ResourceType string    `json:"resource_type"`
	ResourceID   string    `json:"resource_id"`
	PayloadJSON  string    `json:"payload_json,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// Account represents a local user account.
type Account struct {
	ID        int64     `json:"id"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AccountListOptions controls account search, role filtering, and pagination.
type AccountListOptions struct {
	Query  string
	Role   string
	Limit  int
	Offset int
}

// AccountListItem combines a local account with all linked OAuth identities.
type AccountListItem struct {
	Account
	OAuthIdentities []OAuthIdentity `json:"oauth_identities"`
}

// AccountStats summarizes local accounts, roles, and linked OAuth identities.
type AccountStats struct {
	TotalAccounts   int64 `json:"total_accounts"`
	AdminAccounts   int64 `json:"admin_accounts"`
	UserAccounts    int64 `json:"user_accounts"`
	OAuthIdentities int64 `json:"oauth_identities"`
}

// AccountRoleUpdate describes an audited administrator-initiated role change.
type AccountRoleUpdate struct {
	ActorAccountID int64
	AccountID      int64
	Role           string
	AuditActor     string
}

// OAuthIdentity represents an external OAuth identity linked to an account.
type OAuthIdentity struct {
	ID            int64     `json:"id"`
	AccountID     int64     `json:"account_id"`
	OAuthProvider string    `json:"oauth_provider"`
	OAuthSubject  string    `json:"oauth_subject"`
	OAuthLogin    string    `json:"oauth_login"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// GitHubInstallation is a per-account GitHub App installation link.
// Repositories contains repositories observed by runnerd for that installation,
// not the full GitHub App authorization scope.
type GitHubInstallation struct {
	ID              int64     `json:"id"`
	AccountID       int64     `json:"account_id"`
	InstallationID  int64     `json:"installation_id"`
	GitHubAccountID int64     `json:"github_account_id,omitempty"`
	AccountType     string    `json:"account_type,omitempty"`
	AccountLogin    string    `json:"account_login,omitempty"`
	AccountName     string    `json:"account_name,omitempty"`
	AccountAvatar   string    `json:"account_avatar,omitempty"`
	Repositories    []string  `json:"repositories"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type GitHubInstallationAccount struct {
	GitHubAccountID int64  `json:"github_account_id"`
	AccountType     string `json:"account_type"`
	AccountLogin    string `json:"account_login"`
	AccountName     string `json:"account_name,omitempty"`
	AccountAvatar   string `json:"account_avatar,omitempty"`
}

// GitHubInstallationRepositoryAccess preserves repositories within one installation authorization scope.
type GitHubInstallationRepositoryAccess struct {
	InstallationID int64
	Repositories   []string
}

const (
	ForkSponsorshipModeApprovalRequired   = "approval_required"
	ForkSponsorshipModeWritePermission    = "write_permission"
	ForkSponsorshipModeOrganizationMember = "organization_member"
)

type ForkSponsorshipPolicy struct {
	SponsorInstallationID    int64     `json:"sponsor_installation_id"`
	SourceRepositoryID       int64     `json:"source_repository_id"`
	SourceRepositoryFullName string    `json:"source_repository_full_name"`
	Mode                     string    `json:"mode"`
	Enabled                  bool      `json:"enabled"`
	MaxConcurrency           int       `json:"max_concurrency"`
	CreatedAt                time.Time `json:"created_at"`
	UpdatedAt                time.Time `json:"updated_at"`
}

type ForkSponsorshipApproval struct {
	SponsorInstallationID  int64     `json:"sponsor_installation_id"`
	SourceRepositoryID     int64     `json:"source_repository_id"`
	ForkRepositoryID       int64     `json:"fork_repository_id"`
	ForkRepositoryFullName string    `json:"fork_repository_full_name"`
	ForkOwnerID            int64     `json:"fork_owner_id"`
	ForkOwnerLogin         string    `json:"fork_owner_login"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

const (
	AccountSecretTypeSandboxAPIKey        = "sandbox_api_key"
	AccountSecretTypeGitHubOAuthToken     = "github_oauth_token"
	AccountSecretTypeCacheAccessKeyID     = "cache_access_key_id"
	AccountSecretTypeCacheSecretAccessKey = "cache_secret_access_key"
	AccountScopeTypeAccount               = "account"
	AccountScopeTypeGitHubInstall         = "github_installation"
)

// AccountSecret stores an encrypted named secret for one account.
type AccountSecret struct {
	ID             int64     `json:"id"`
	ScopeType      string    `json:"scope_type"`
	ScopeID        int64     `json:"scope_id"`
	KeyType        string    `json:"key_type"`
	EncryptedValue string    `json:"-"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// AccountPreference stores a non-secret structured preference for one account.
type AccountPreference struct {
	ID        int64     `json:"id"`
	ScopeType string    `json:"scope_type"`
	ScopeID   int64     `json:"scope_id"`
	Namespace string    `json:"namespace"`
	Key       string    `json:"key"`
	ValueJSON string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type SandboxServiceDefault struct {
	ID              int64      `json:"id"`
	Enabled         bool       `json:"enabled"`
	AudienceMode    string     `json:"audience_mode"`
	APIURL          string     `json:"api_url"`
	APIKeyEncrypted string     `json:"-"`
	APIKeyUpdatedAt *time.Time `json:"api_key_updated_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

const (
	SandboxServiceDefaultAudienceModeAll      = "all"
	SandboxServiceDefaultAudienceModeSelected = "selected"
)

type SandboxServiceDefaultAudience struct {
	ID              int64     `json:"id"`
	GitHubAccountID int64     `json:"github_account_id"`
	AccountType     string    `json:"account_type"`
	AccountLogin    string    `json:"account_login"`
	AccountName     string    `json:"account_name,omitempty"`
	AccountAvatar   string    `json:"account_avatar,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type RunnerRequestStore interface {
	WithRunnerAdmission(ctx context.Context, mutation func(Store) error) error
	ClaimNetworkDiagnostic(ctx context.Context, st RunnerState, token string, timeout, cooldown time.Duration) (time.Duration, error)
	FinishNetworkDiagnostic(ctx context.Context, st RunnerState, token, message string, cooldown time.Duration) error
	ClaimRunnerWatch(ctx context.Context, st RunnerState, token string, ttl time.Duration) (bool, error)
	RenewRunnerWatch(ctx context.Context, id, token string, ttl time.Duration) (bool, error)
	ListExpiredRunnerWatches(ctx context.Context, limit int) ([]RunnerWatchCandidate, error)
	BeginRunnerCreation(st RunnerState, ttl time.Duration) error
	BeginRunnerCleanup(ctx context.Context, st RunnerState, observedWatch, token string, ttl time.Duration) error
	WriteCleanupState(st RunnerState, token string) error
	AppendRunnerCleanupEvent(ctx context.Context, st RunnerState, token, stage, message string) error
	ResolveUnknownSandboxCreation(ctx context.Context, st RunnerState, token string, acceptUnknownResult bool, audit AuditEvent) error
	RecordLateRunnerExit(ctx context.Context, observed RunnerState) (bool, error)
	ReleaseRunnerCleanup(ctx context.Context, id, token string) error
	BindCleanupGitHubRunner(ctx context.Context, id, token string, runnerID int64) error
	RecordRunnerCleanup(ctx context.Context, id, token string, step RunnerCleanupStep) error
	DispatchJITRegistration(ctx context.Context, id, token, attempt string) error
	RecordJITRegistrationResult(ctx context.Context, attempt RunnerState, runnerID int64) error
	DispatchSandboxCreate(ctx context.Context, id, token, attempt string) error
	RecordSandboxCreateResult(ctx context.Context, attempt RunnerState, sandboxID string) error
	AdoptRunningWatch(st RunnerState, token string, ttl time.Duration) error
	WriteWatchedState(st RunnerState, token string) error
	WithRunnerEnqueue(ctx context.Context, mutation func(Store) error) error
	WithRunnerCatalogMutation(ctx context.Context, mutation func(Store) error) error
	Ensure() error
	CreateRequest(req RunnerRequest, payload []byte) (bool, RunnerState, error)
	CreateRejectedRequest(req RunnerRequest, payload []byte, reason string) (bool, RunnerState, error)
	ReadRequest(id string) (RunnerRequest, error)
	ReadState(id string) (RunnerState, error)
	AppendRunnerCacheEvent(ctx context.Context, id, attempt, message string) error
	WriteState(st RunnerState) error
	ListStates() ([]RunnerState, error)
	ListActiveStates() ([]RunnerState, error)
	ListMismatchedCompletedStates(limit int) ([]RunnerState, error)
	ListFailedWorkflowJobStates(limit int) ([]RunnerState, error)
	ListStatesPage(options RunnerRequestListOptions) ([]RunnerState, int64, error)
	ListStatesCursor(ctx context.Context, options RunnerRequestListOptions, after *RunnerRequestCursor) ([]RunnerState, bool, error)
	GetRunnerRequestMetrics(ctx context.Context) (RunnerRequestMetrics, error)
	ListRunnerRequestRepositories(options RunnerRequestRepositoryListOptions) ([]string, bool, error)
	ListStatesForRepositories(repositories []string, limit int) ([]RunnerState, error)
	ListStatesForGitHubInstallations(installationIDs []int64, limit int) ([]RunnerState, error)
	ListStatesForGitHubInstallationRepositories(access []GitHubInstallationRepositoryAccess, limit, offset int) ([]RunnerState, int64, error)
	ActiveCount() (int, error)
	InFlightCount() (int, error)
	RunnerCapacityCounts(req RunnerRequest) (RunnerCapacityCounts, error)
	InFlightCountForRepositoryOwner(owner string) (int, error)
	InFlightCountForRepository(repositoryFullName string) (int, error)
	ActiveCountForProfile(name string) (int, error)
	InFlightCountForProfile(name string) (int, error)
	ActiveCountForProfileScope(source string, scope RunnerProfileScope, name string) (int, error)
	InFlightCountForProfileScope(source string, scope RunnerProfileScope, name string) (int, error)
	ClaimNextRunnable(workerID string, leaseTTL time.Duration) (RunnerRequest, RunnerState, bool, error)
	WriteQueuedClaim(st RunnerState, owner string) error
	RetryRequest(id string, now time.Time) (RunnerState, error)
	AppendLog(id, name string, data []byte)
	AppendStagedLog(id, name, stage string, data []byte)
	ReadLog(id, name string, maxBytes int64) ([]byte, error)
	ListRunnerEvents(id string, beforeID int64, limit int, eventTypes ...string) ([]RunnerEvent, bool, error)
	ListRunnerEventsAfter(id string, afterID int64, limit int, eventTypes ...string) ([]RunnerEvent, bool, error)
}

type RunnerCatalogStore interface {
	ListProfiles() ([]RunnerProfile, error)
	ListProfilesContext(ctx context.Context) ([]RunnerProfile, error)
	GetProfile(name string) (RunnerProfile, error)
	UpsertProfile(profile RunnerProfile) (RunnerProfile, error)
	UpsertProfileIfUnchanged(profile RunnerProfile, expectedUpdatedAt *time.Time) (RunnerProfile, error)
	DeleteProfile(name string) error
	MatchProfile(repositoryFullName string, labels []string) (ProfileMatch, error)
	ListEffectiveProfiles(scope RunnerProfileScope) ([]EffectiveRunnerProfile, error)
	MatchProfileForScope(scope RunnerProfileScope, repositoryFullName string, labels []string) (ProfileMatch, error)
	ListScopedProfiles(scope RunnerProfileScope) ([]ScopedRunnerProfile, error)
	GetScopedProfile(scope RunnerProfileScope, name string) (ScopedRunnerProfile, error)
	UpsertScopedProfileIfUnchanged(profile ScopedRunnerProfile, expectedUpdatedAt *time.Time) (ScopedRunnerProfile, error)
	DeleteScopedProfileIfUnchanged(scope RunnerProfileScope, name string, expectedUpdatedAt *time.Time) error
}

type IdentityStore interface {
	GetAccount(accountID int64) (Account, error)
	GetAccountByOAuthIdentity(provider, subject string) (Account, OAuthIdentity, error)
	GetOAuthIdentityForAccount(accountID int64, provider string) (OAuthIdentity, error)
	ListAccounts(options AccountListOptions) ([]AccountListItem, int64, error)
	GetAccountStats() (AccountStats, error)
	UpdateAccountRoleWithAudit(update AccountRoleUpdate) (Account, error)
	EnsureAccountForOAuthIdentity(identity OAuthIdentity, role string) (Account, OAuthIdentity, error)
	UpsertAccountForOAuthIdentity(identity OAuthIdentity, role string) (Account, OAuthIdentity, error)
	LinkOAuthIdentityToAccount(accountID int64, identity OAuthIdentity) (Account, OAuthIdentity, error)
}

type GitHubInstallationStore interface {
	ReadRepositoryAccessSnapshot(ctx context.Context, accountID int64) (RepositoryAccessSnapshot, error)
	RequestRepositoryAccessRefresh(ctx context.Context, accountID int64) error
	ClaimRepositoryAccessRefresh(ctx context.Context, accountID int64) (string, error)
	FinishRepositoryAccessRefresh(ctx context.Context, accountID int64, claim string, result RepositoryAccessResult) error
	ListGitHubInstallations(accountID int64) ([]GitHubInstallation, error)
	ListGitHubInstallationAccounts() ([]GitHubInstallationAccount, error)
	GitHubInstallationAccountForInstallation(installationID int64) (GitHubInstallationAccount, error)
	GitHubInstallationAccountForLogin(accountLogin string) (GitHubInstallationAccount, error)
	GetGitHubInstallationOwner(installationID int64) (GitHubInstallationAccount, error)
	UpsertGitHubInstallationOwner(installationID int64, owner GitHubInstallationAccount) (GitHubInstallationAccount, error)
	GitHubInstallationScopeForAccountLogin(accountLogin string) (int64, bool, error)
	AccountScopeForPersonalGitHubInstallation(installationID int64) (int64, bool, error)
	UpsertGitHubInstallation(installation GitHubInstallation) (GitHubInstallation, error)
	DeleteGitHubInstallation(accountID, id int64) error
}

type AccountSecretStore interface {
	CompareAndSwapCacheDefault(previous, next string) error
	GetAccountSecret(scopeType string, scopeID int64, keyType string) (AccountSecret, error)
	UpsertAccountSecret(secret AccountSecret) (AccountSecret, error)
	DeleteAccountSecret(scopeType string, scopeID int64, keyType string) error
}

type AccountPreferenceStore interface {
	GetAccountPreference(scopeType string, scopeID int64, namespace, key string) (AccountPreference, error)
	DeleteAccountPreference(scopeType string, scopeID int64, namespace, key string) error
	UpsertAccountPreference(preference AccountPreference) (AccountPreference, error)
	UpsertAccountPreferenceAndSecret(preference AccountPreference, secret *AccountSecret) (AccountPreference, *AccountSecret, error)
	UpsertAccountPreferenceAndSecrets(preference AccountPreference, secrets ...AccountSecret) (AccountPreference, error)
	UpsertAccountPreferenceAndDeleteSecret(preference AccountPreference, secret AccountSecret) (AccountPreference, error)
}

type SandboxServiceDefaultStore interface {
	GetSandboxServiceDefault() (SandboxServiceDefault, error)
	UpsertSandboxServiceDefault(defaultConfig SandboxServiceDefault) (SandboxServiceDefault, error)
	UpdateSandboxServiceDefaultPreservingAPIKey(defaultConfig SandboxServiceDefault) (SandboxServiceDefault, error)
	DeleteSandboxServiceDefaultAPIKey() error
	ListSandboxServiceDefaultAudiences() ([]SandboxServiceDefaultAudience, error)
	UpsertSandboxServiceDefaultAudience(audience SandboxServiceDefaultAudience) (SandboxServiceDefaultAudience, error)
	DeleteSandboxServiceDefaultAudience(id int64) error
	SandboxServiceDefaultAudienceContains(githubAccountID int64, accountType string) (bool, error)
}

type ForkSponsorshipStore interface {
	ListForkSponsorshipPolicies(sponsorInstallationID int64) ([]ForkSponsorshipPolicy, error)
	GetForkSponsorshipPolicy(sponsorInstallationID, sourceRepositoryID int64) (ForkSponsorshipPolicy, error)
	GetForkSponsorshipPolicyBySourceRepositoryID(sourceRepositoryID int64) (ForkSponsorshipPolicy, error)
	CreateForkSponsorshipPolicy(policy ForkSponsorshipPolicy) (ForkSponsorshipPolicy, error)
	UpdateForkSponsorshipPolicy(policy ForkSponsorshipPolicy) (ForkSponsorshipPolicy, error)
	UpsertForkSponsorshipPolicy(policy ForkSponsorshipPolicy) (ForkSponsorshipPolicy, error)
	DeleteForkSponsorshipPolicy(sponsorInstallationID, sourceRepositoryID int64) error
	ListForkSponsorshipApprovals(sponsorInstallationID, sourceRepositoryID int64) ([]ForkSponsorshipApproval, error)
	GetForkSponsorshipApproval(sourceRepositoryID, forkRepositoryID int64) (ForkSponsorshipApproval, error)
	UpsertForkSponsorshipApproval(approval ForkSponsorshipApproval) (ForkSponsorshipApproval, error)
	DeleteForkSponsorshipApproval(sponsorInstallationID, sourceRepositoryID, forkRepositoryID int64) error
	InFlightCountForForkSponsorship(sponsorInstallationID, sourceRepositoryID int64) (int, error)
}

type AuditStore interface {
	AppendAuditEvent(event AuditEvent) (AuditEvent, error)
	ApplyMutationWithAudit(event AuditEvent, mutation func(Store) error) (AuditEvent, error)
	ListAuditEvents(limit int) ([]AuditEvent, error)
}

type DeploymentStore interface {
	ClaimDeploymentWork(ctx context.Context, d Deployment, token string, ttl time.Duration) (bool, error)
	RenewDeploymentWork(ctx context.Context, id, token string, ttl time.Duration) (bool, error)
	ReleaseDeploymentWork(ctx context.Context, id, token string) error
	UpdateClaimedDeployment(d Deployment, token string) error
	RecordDeploymentSandbox(ctx context.Context, d Deployment) error
	CreateDeployment(deployment Deployment) (Deployment, error)
	CreateDeploymentWithScopeLimit(deployment Deployment, maxConcurrent int) (Deployment, error)
	GetDeployment(id string) (Deployment, error)
	ListDeploymentsForAccount(accountID int64, options DeploymentListOptions) ([]Deployment, int64, error)
	ListAuthorizedDeployments(access []GitHubInstallationRepositoryAccess, options DeploymentListOptions) ([]Deployment, int64, error)
	ListAuthorizedDeploymentsWithCounts(access []GitHubInstallationRepositoryAccess, options DeploymentListOptions) ([]Deployment, int64, DeploymentStatusCounts, error)
	CountAuthorizedDeploymentsByStatus(access []GitHubInstallationRepositoryAccess, options DeploymentListOptions) (DeploymentStatusCounts, error)
	ListDeploymentRepositories(access []GitHubInstallationRepositoryAccess, repository string, limit, offset int) ([]DeploymentRepository, bool, error)
	ListActiveDeployments() ([]Deployment, error)
	ListDeploymentWork(kind, afterID string, limit int, now time.Time) ([]Deployment, bool, error)
	FillDeploymentPullRequestTitle(id, ref, title string) error
	UpdateDeployment(deployment Deployment) error
	RetryDeployment(deployment Deployment, expiresAt time.Time) error
	RetryDeploymentWithScopeLimit(deployment Deployment, expiresAt time.Time, maxConcurrent int) error
	ListDeploymentRevisions(id string, beforeNumber int64, limit int) ([]DeploymentRevision, bool, error)
	GetDeploymentRevision(id string, number int64) (DeploymentRevision, error)
	LastSuccessfulDeploymentRevisionNumber(id string) (int64, error)
	ListDeploymentRevisionEvents(id string, number, beforeID, afterID int64, limit int) ([]DeploymentEvent, bool, error)
	PruneDeployments(before time.Time, limit int) (int, error)
	AppendDeploymentEvent(event DeploymentEvent) error
	ListDeploymentEvents(id string, beforeID int64, limit int) ([]DeploymentEvent, bool, error)
	ListDeploymentEventsAfter(id string, afterID int64, limit int) ([]DeploymentEvent, bool, error)
}

// RunnerCapacityCounts describes the same active population across admission limits.
type RunnerCapacityCounts struct {
	Global     int `gorm:"column:global_count"`
	Profile    int
	Account    int
	Repository int
}

type TerminalStore interface {
	CreateTerminalSession(context.Context, TerminalSession) error
	TouchTerminalSession(context.Context, string, string, bool) (bool, error)
	FinishTerminalSession(context.Context, string, string, string, string) error
	ExpireTerminalSessions(context.Context) error
	GetTerminalSession(context.Context, string) (TerminalSession, error)
}

type Store interface {
	SaveReportSnapshot(context.Context, string, time.Time, int, []byte) error
	SaveSpecReportSnapshot(context.Context, string, string, time.Time, int, []byte) (SpecReportSnapshot, error)
	LoadReportSnapshot(context.Context, string, time.Time) ([]byte, error)
	RecordJobTimes(context.Context, string, int64, JobTimeObservation) error
	ReadRunnerReport(context.Context, RunnerReportQuery, time.Time) (*RunnerReport, error)
	ReadReportBacklog(context.Context, RunnerReportQuery, string, int, time.Time) ([]ReportBacklogItem, bool, error)
	ReadRunnerReportActive(context.Context, RunnerReportQuery) (map[string]int64, error)
	TerminalStore
	RunnerRequestStore
	RunnerCatalogStore
	IdentityStore
	GitHubInstallationStore
	AccountSecretStore
	AccountPreferenceStore
	SandboxServiceDefaultStore
	ForkSponsorshipStore
	AuditStore
	DeploymentStore
}

type Options struct {
	Backend              string
	DatabaseDSN          string
	MigrateOnStart       bool
	PostgresMaxOpenConns int
}
