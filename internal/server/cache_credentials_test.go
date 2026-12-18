package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/qiniu/ci-runner/internal/sandboxrunner"
	"github.com/qiniu/ci-runner/internal/state"
)

func cacheRefreshFixture(t *testing.T) (*Server, string, state.RunnerState) {
	t.Helper()
	store := state.New(t.TempDir())
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo/actions/jobs/700" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"id":700,"status":"in_progress","runner_name":"e2b-refresh"}`)
	}))
	t.Cleanup(api.Close)
	s := newTestServerWithoutLoops(t, store, api.URL, &fakeSandbox{}, 1)
	s.cfg.SandboxTimeout = 24 * time.Hour
	s.cfg.GitHubOAuthRedirectURL = "https://runner.example.test/auth/github/callback"
	s.cfg.CacheSTSEndpoint = "https://sts.example.test"
	ak, _ := encryptSecret("owner-ak", s.cfg.AuthEncryptionKey.Value())
	sk, _ := encryptSecret("owner-sk", s.cfg.AuthEncryptionKey.Value())
	_, err := store.UpsertAccountPreferenceAndSecrets(state.AccountPreference{ScopeType: "github_installation", ScopeID: 17, Namespace: "cache", Key: "s3", ValueJSON: `{"bucket":"cache-bucket"}`},
		state.AccountSecret{ScopeType: "github_installation", ScopeID: 17, KeyType: state.AccountSecretTypeCacheAccessKeyID, EncryptedValue: ak},
		state.AccountSecret{ScopeType: "github_installation", ScopeID: 17, KeyType: state.AccountSecretTypeCacheSecretAccessKey, EncryptedValue: sk})
	if err != nil {
		t.Fatal(err)
	}
	_, st, err := store.CreateRequest(state.RunnerRequest{ID: "refresh", JobID: 700, RunnerName: "e2b-refresh", GitHubInstallationID: 17, RepositoryFullName: "owner/repo"}, []byte(`{"workflow_job":{"run_id":42,"run_attempt":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	st.Status, st.ProvisionAttemptID, st.SandboxID, st.ProcessPID = state.StatusRunning, "attempt-a", "sandbox-a", 123
	st.SandboxAPIURL = "https://cn-yangzhou-1-sandbox.qiniuapi.com"
	st.LastAttemptAt = time.Now().Add(-23 * time.Hour)
	if err := store.WriteState(st); err != nil {
		t.Fatal(err)
	}
	st, _ = store.ReadState(st.ID)
	req, _ := store.ReadRequest(st.ID)
	storage, err := s.cacheStorageForInstallation(context.Background(), 17, st.SandboxAPIURL)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, token, err := s.issueCacheRefresh(req, st, storage, cacheScopeDecision{ReadScopes: []string{"scopes/pr-7", "scopes/branch-main"}})
	if err != nil {
		t.Fatal(err)
	}
	if endpoint != "https://runner.example.test/cache/credentials" {
		t.Fatal(endpoint)
	}
	return s, token, st
}

func requestCacheCredentials(s *Server, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, cacheCredentialsPath, nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func successfulCacheTransport(t *testing.T, calls *atomic.Int32, beforeReturn func()) *http.Client {
	t.Helper()
	return &http.Client{Transport: profileValidationTransportFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		var request qiniuSTSRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		if request.DurationSeconds > 3600 || request.DurationSeconds <= 0 {
			t.Errorf("duration=%d", request.DurationSeconds)
		}
		if strings.Contains(request.Policy, "kodo/upload") || !strings.Contains(request.Policy, "scopes/pr-7") {
			t.Errorf("read-only policy changed: %s", request.Policy)
		}
		if beforeReturn != nil {
			beforeReturn()
		}
		body := fmt.Sprintf(`{"data":{"credential":{"access_key":"sts-ak","secret_key":"sts-sk","session_token":"sts-token","expiration":%q}}}`, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
}

func TestCacheRefreshSupportsLongJobsAndServerRestart(t *testing.T) {
	s, token, _ := cacheRefreshFixture(t)
	var calls atomic.Int32
	s.cacheSTS = successfulCacheTransport(t, &calls, nil)
	// The grant is portable to a second process with the same config/store;
	// no original node's in-memory session or watch ownership is required.
	peer := newTestServerWithoutLoops(t, s.store, "", &fakeSandbox{}, 1)
	peer.gh = s.gh
	peer.cfg, peer.cacheSTS = s.cfg, s.cacheSTS
	for _, server := range []*Server{s, peer} {
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				w := requestCacheCredentials(server, token)
				if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
					t.Errorf("status=%d body=%s", w.Code, w.Body.String())
				}
			})
		}
		wg.Wait()
	}
	if calls.Load() != 2 {
		t.Fatalf("STS calls=%d, expected one per process", calls.Load())
	}
	if s.cfg.SandboxTimeout != 24*time.Hour {
		t.Fatal("Sandbox timeout shortened")
	}
}

func TestCacheRefreshRevokesStoppedRetriedExpiredOrChangedConfiguration(t *testing.T) {
	for _, kind := range []string{"stopped", "retry", "manual_stop", "expired", "tampered", "key_rotation", "inflight_stop"} {
		t.Run(kind, func(t *testing.T) {
			s, token, st := cacheRefreshFixture(t)
			var calls atomic.Int32
			s.cacheSTS = successfulCacheTransport(t, &calls, nil)
			switch kind {
			case "stopped":
				st.Status = state.StatusCompleted
			case "retry":
				st.ProvisionAttemptID = "attempt-b"
			case "manual_stop":
				st.ManualStopRequested = true
			case "expired":
				plaintext, _ := decryptSecret(token, s.cacheRefreshKey())
				var grant cacheRefreshGrant
				_ = json.Unmarshal([]byte(plaintext), &grant)
				grant.ExpiresAt = time.Now().Add(-time.Second).Unix()
				encoded, _ := json.Marshal(grant)
				token, _ = encryptSecret(string(encoded), s.cacheRefreshKey())
			case "tampered":
				token = "x" + token
			case "key_rotation":
				s.cfg.AuthEncryptionKey = "other-key"
			case "inflight_stop":
				s.cacheSTS = successfulCacheTransport(t, &calls, func() {
					current, _ := s.store.ReadState(st.ID)
					current.Status = state.StatusStopping
					if err := s.store.WriteState(current); err != nil {
						t.Error(err)
					}
				})
			}
			if kind == "stopped" || kind == "retry" || kind == "manual_stop" {
				if err := s.store.WriteState(st); err != nil {
					t.Fatal(err)
				}
			}
			w := requestCacheCredentials(s, token)
			if w.Code != 401 && w.Code != 403 {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if kind != "inflight_stop" && calls.Load() != 0 {
				t.Fatal("unauthorized STS call")
			}
			if strings.Contains(w.Body.String(), "sts-sk") {
				t.Fatal("returned revoked credential")
			}
		})
	}
}

func TestCacheRefreshConfigEditRevokesCachedCredentials(t *testing.T) {
	s, token, _ := cacheRefreshFixture(t)
	var calls atomic.Int32
	s.cacheSTS = successfulCacheTransport(t, &calls, nil)
	if w := requestCacheCredentials(s, token); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	_, err := s.store.UpsertAccountPreferenceAndSecrets(state.AccountPreference{ScopeType: "github_installation", ScopeID: 17, Namespace: "cache", Key: "s3", ValueJSON: `{"bucket":"different-bucket"}`})
	if err != nil {
		t.Fatal(err)
	}
	if w := requestCacheCredentials(s, token); w.Code != 403 {
		t.Fatalf("status=%d", w.Code)
	}
	if calls.Load() != 1 {
		t.Fatal("called provider after config edit")
	}
}

func TestCacheSTSFailureIsSafeAndRetainedOnceInTimeline(t *testing.T) {
	s, token, st := cacheRefreshFixture(t)
	var calls atomic.Int32
	s.cacheSTS = &http.Client{Transport: profileValidationTransportFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"error":"duration_seconds is too long, exceed 3600; owner-sk sts-token signed-header-secret"}`))}, nil
	})}
	for range 3 {
		w := requestCacheCredentials(s, token)
		if w.Code != 503 || !strings.Contains(w.Body.String(), "duration_exceeded") {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		for _, secret := range []string{"owner-sk", "sts-token", "signed-header-secret"} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatal("secret in response")
			}
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("failure not backed off: %d", calls.Load())
	}
	events, _, err := s.store.ListRunnerEvents(st.ID, 0, 20)
	if err != nil || len(events) != 1 || events[0].Stage != "cache_sts" || !strings.Contains(events[0].Message, "maximum duration_seconds=3600") {
		t.Fatalf("events=%#v err=%v", events, err)
	}
	if strings.Contains(events[0].Message, "owner-sk") {
		t.Fatal("secret in timeline")
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, adminRequest(http.MethodGet, "/runner_requests/refresh/events", nil))
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("cache_sts")) {
		t.Fatalf("timeline API=%d %s", w.Code, w.Body.String())
	}
}

func TestCacheSTSDurationSupports24HoursWithoutExceedingProviderLimit(t *testing.T) {
	for _, lifetime := range []time.Duration{0, time.Hour, 24 * time.Hour, 48 * time.Hour} {
		if got := cacheSTSDurationSeconds(lifetime); got != 3600 {
			t.Fatalf("%s -> %d", lifetime, got)
		}
	}
}

func TestCacheRefreshAtEndOf24HourGrantAndAfterCredentialExpiry(t *testing.T) {
	s, token, _ := cacheRefreshFixture(t)
	plaintext, err := decryptSecret(token, s.cacheRefreshKey())
	if err != nil {
		t.Fatal(err)
	}
	var grant cacheRefreshGrant
	if err := json.Unmarshal([]byte(plaintext), &grant); err != nil {
		t.Fatal(err)
	}
	// Simulate the original 24-hour grant reaching its final post-job minutes.
	grant.ExpiresAt = time.Now().Add(4 * time.Minute).Unix()
	encoded, _ := json.Marshal(grant)
	token, err = encryptSecret(string(encoded), s.cacheRefreshKey())
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	s.cacheSTS = successfulCacheTransport(t, &calls, nil)
	for range 2 {
		w := requestCacheCredentials(s, token)
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		var credentials CacheSTSCredentials
		if err := json.Unmarshal(w.Body.Bytes(), &credentials); err != nil {
			t.Fatal(err)
		}
		if credentials.Expiration.After(time.Now().Add(time.Hour)) {
			t.Fatal("credential exceeds one hour")
		}
	}
	if calls.Load() != 1 {
		t.Fatal("post-job credential was not cached")
	}
	// Force the locally cached STS to expire; the still-live grant must renew it.
	expireCacheRefreshEntry(s)
	if w := requestCacheCredentials(s, token); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if calls.Load() != 2 {
		t.Fatal("expired STS was reused")
	}
}

func expireCacheRefreshEntry(s *Server) {
	s.cacheCredentials.mu.Lock()
	for key, entry := range s.cacheCredentials.entries {
		entry.retryAt = time.Now().Add(-time.Minute)
		s.cacheCredentials.entries[key] = entry
	}
	s.cacheCredentials.mu.Unlock()
}

func TestCacheRefreshEndpointConfiguration(t *testing.T) {
	s, _, _ := cacheRefreshFixture(t)
	for _, endpoint := range []string{"http://runner.example/cache/credentials", "https://user:pass@runner.example/cache/credentials", "https://runner.example/cache/credentials?token=secret", "https://runner.example/other"} {
		s.cfg.CacheCredentialsURL = endpoint
		if _, err := s.cacheCredentialsURL(); err == nil || strings.Contains(cacheFailureReason(err), endpoint) {
			t.Fatalf("unsafe endpoint: %q, %v", endpoint, err)
		}
	}
	s.cfg.CacheCredentialsURL = "https://cache.example/cache/credentials"
	if got, err := s.cacheCredentialsURL(); err != nil || got != s.cfg.CacheCredentialsURL {
		t.Fatalf("%q %v", got, err)
	}
}

func TestCacheSTSLifecycleRetainsInitialFailureAndInjectsRefresh(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint("failure=", fail), func(t *testing.T) {
			fixture, _, _ := cacheRefreshFixture(t)
			events := &lifecycleEventRecorder{}
			var started atomic.Bool
			var calls atomic.Int32
			githubServer := newLifecycleGitHubServer(t, events)
			defer githubServer.Close()
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/repos/o/r/actions/jobs/701" {
					if started.Load() {
						fmt.Fprint(w, `{"id":701,"status":"in_progress","runner_name":"e2b-initial-cache"}`)
					} else {
						fmt.Fprint(w, `{"id":701,"status":"queued"}`)
					}
					return
				}
				if r.URL.Path == "/repos/o/r" {
					writeJSON(w, 200, map[string]string{"full_name": "o/r", "default_branch": "main"})
					return
				}
				githubServer.Config.Handler.ServeHTTP(w, r)
			}))
			defer api.Close()
			upsertLifecycleProfile(t, fixture.store, state.RunnerProfile{Name: "custom", Labels: []string{"self-hosted", "custom"}, TemplateID: "custom-template", Enabled: true, MaxConcurrency: 10})
			sandbox := &lifecycleSandboxService{events: events, startResult: &sandboxrunner.StartResult{SandboxID: "sandbox", PID: 123}}
			s := newRunnerLifecycleTestServer(t, fixture.store, api.URL, sandbox)
			s.cfg.AuthEncryptionKey = fixture.cfg.AuthEncryptionKey
			s.cfg.SandboxRegions = append(s.cfg.SandboxRegions[:0:0], fixture.cfg.SandboxRegions...)
			// The injected Sandbox fake returns an empty config snapshot. Map
			// that test-only snapshot to the same region as the saved request.
			for _, region := range fixture.cfg.SandboxRegions {
				if region.SandboxAPIURL == "https://cn-yangzhou-1-sandbox.qiniuapi.com" {
					region.SandboxAPIURL = ""
					s.cfg.SandboxRegions = append(s.cfg.SandboxRegions, region)
					break
				}
			}
			s.cfg.SandboxTimeout = 24 * time.Hour
			s.cfg.GitHubOAuthRedirectURL = fixture.cfg.GitHubOAuthRedirectURL
			s.cfg.CacheSTSEndpoint = fixture.cfg.CacheSTSEndpoint
			s.cacheSTS = &http.Client{Transport: profileValidationTransportFunc(func(r *http.Request) (*http.Response, error) {
				calls.Add(1)
				var request qiniuSTSRequest
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
				}
				if request.DurationSeconds != 3600 {
					t.Errorf("duration=%d", request.DurationSeconds)
				}
				status, body := 200, fmt.Sprintf(`{"data":{"credential":{"access_key":"sts-ak","secret_key":"sts-sk","session_token":"sts-token","expiration":%q}}}`, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
				if fail {
					status, body = 400, `{"error":"duration_seconds is too long, exceed 3600 SECRET"}`
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			if _, _, err := fixture.store.CreateRequest(state.RunnerRequest{ID: "initial-cache", JobID: 701, Source: "test", GitHubInstallationID: 17, RepositoryFullName: "o/r", Labels: []string{"self-hosted", "custom"}, ProfileName: "custom", RunnerName: "e2b-initial-cache", SandboxAPIURL: "https://cn-yangzhou-1-sandbox.qiniuapi.com"}, nil); err != nil {
				t.Fatal(err)
			}
			go s.startClaimedRunner(s.loopCtx, queuedRunnerForTest(t, s.store, "initial-cache", "worker-cache"))
			waitForState(t, s.store, "initial-cache", state.StatusRunning)
			inputs := sandbox.startInputs()
			if len(inputs) != 1 || inputs[0].Timeout != 24*time.Hour {
				t.Fatal("24-hour Runner did not start")
			}
			if calls.Load() != 0 || inputs[0].CacheCredentialsToken == "" {
				t.Fatal("expected only an unredeemed grant before assignment")
			}
			started.Store(true)
			r := httptest.NewRequest(http.MethodPost, cacheCredentialsPath, nil)
			r.Header.Set("Authorization", "Bearer "+inputs[0].CacheCredentialsToken)
			r.Header.Set("X-Runnerd-Cache-Bootstrap", "1")
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if fail && w.Code != 503 || !fail && (w.Code != 200 || !strings.Contains(w.Body.String(), "RUNS_ON_S3_ACCESS_KEY_ID=sts-ak\n")) {
				t.Fatalf("bootstrap returned %d", w.Code)
			}
			retained, _, err := s.store.ListRunnerEvents("initial-cache", 0, 100)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, event := range retained {
				if event.Stage == "cache_sts" {
					found = true
					if !strings.Contains(event.Message, "phase=initial_credentials") || !strings.Contains(event.Message, "duration_exceeded") || strings.Contains(event.Message, "SECRET") {
						t.Fatalf("bad diagnostic: %s", event.Message)
					}
				}
			}
			if found != fail {
				t.Fatalf("initial failure retained=%v want=%v", found, fail)
			}
		})
	}
}

func TestCacheRefreshCallerCancellationDoesNotPoisonSharedCredentials(t *testing.T) {
	s, token, _ := cacheRefreshFixture(t)
	entered := make(chan context.Context, 1)
	release := make(chan struct{})
	var calls atomic.Int32
	s.cacheSTS = &http.Client{Transport: profileValidationTransportFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		entered <- r.Context()
		select {
		case <-r.Context().Done():
			return nil, r.Context().Err()
		case <-release:
		}
		body := fmt.Sprintf(`{"data":{"credential":{"access_key":"sts-ak","secret_key":"sts-sk","session_token":"sts-token","expiration":%q}}}`, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := httptest.NewRequest(http.MethodPost, cacheCredentialsPath, nil).WithContext(ctx)
	r.Header.Set("Authorization", "Bearer "+token)
	done := make(chan struct{})
	go func() { defer close(done); s.ServeHTTP(httptest.NewRecorder(), r) }()
	var providerCtx context.Context
	select {
	case providerCtx = <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("STS call did not start")
	}
	cancel()
	if providerCtx.Err() != nil {
		t.Error("caller canceled the shared STS operation")
	}
	close(release)
	<-done
	w := requestCacheCredentials(s, token)
	if w.Code != 200 || calls.Load() != 1 {
		t.Fatalf("next caller poisoned: status=%d calls=%d", w.Code, calls.Load())
	}
}

func TestCacheSTSFailureRetainedAfterCallerCancellation(t *testing.T) {
	s, _, st := cacheRefreshFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s.recordCacheFailure(ctx, st.ID, st.ProvisionAttemptID, "refresh", &cacheSTSError{Reason: "request_timed_out"})
	events, _, err := s.store.ListRunnerEvents(st.ID, 0, 20)
	if err != nil || len(events) != 1 || events[0].Stage != "cache_sts" || !strings.Contains(events[0].Message, "request_timed_out") {
		t.Fatalf("lost failure after timeout: %#v %v", events, err)
	}
}

func TestCacheRefreshEquivalentCapabilityCannotBypassFailureBackoff(t *testing.T) {
	s, token, _ := cacheRefreshFixture(t)
	var calls atomic.Int32
	s.cacheSTS = &http.Client{Transport: profileValidationTransportFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("unavailable"))}, nil
	})}
	// decryptSecret accepts outer whitespace. Equivalent authenticated grants
	// must share the same cache/retained-error budget regardless of formatting.
	for _, presentation := range []string{token, " " + token, token + " ", "  " + token} {
		w := requestCacheCredentials(s, presentation)
		if w.Code != 503 && w.Code != 401 {
			t.Fatalf("status=%d", w.Code)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("equivalent capability bypassed backoff: calls=%d", calls.Load())
	}
}

func TestCacheRefreshAssignmentLookupBackoff(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		limited bool
	}{
		{"rate limited", 429, false},
		{"secondary limit", 403, true},
		{"unavailable", 503, false},
		{"timeout", 408, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, token, st := cacheRefreshFixture(t)
			var lookups, issued atomic.Int32
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if lookups.Add(1) == 1 {
					if tc.limited {
						w.Header().Set("Retry-After", "30")
					}
					http.Error(w, "private-upstream-detail", tc.status)
					return
				}
				fmt.Fprint(w, `{"id":700,"status":"in_progress","runner_name":"e2b-refresh"}`)
			}))
			t.Cleanup(api.Close)
			s.gh = newTestServerWithoutLoops(t, s.store, api.URL, &fakeSandbox{}, 1).gh
			s.cacheSTS = successfulCacheTransport(t, &issued, nil)
			for range 5 {
				w := requestCacheCredentials(s, token)
				if w.Code != 503 || w.Header().Get("Retry-After") != "30" || strings.Contains(w.Body.String(), "private-upstream-detail") {
					t.Fatalf("expected redacted retryable error, status=%d", w.Code)
				}
			}
			if lookups.Load() != 1 || issued.Load() != 0 {
				t.Fatalf("during backoff: lookups=%d issued=%d", lookups.Load(), issued.Load())
			}
			events, _, err := s.store.ListRunnerEvents(st.ID, 0, 20)
			if err != nil || len(events) != 1 || !strings.Contains(events[0].Message, "GitHub job assignment lookup unavailable") || strings.Contains(events[0].Message, "private-upstream-detail") {
				t.Fatal("expected one redacted assignment lookup diagnostic")
			}
			expireCacheRefreshEntry(s)
			if w := requestCacheCredentials(s, token); w.Code != 200 || lookups.Load() != 2 || issued.Load() != 1 {
				t.Fatalf("after backoff: status=%d lookups=%d issued=%d", w.Code, lookups.Load(), issued.Load())
			}
		})
	}
}

func TestCacheRefreshAssignmentDenialAndRevocation(t *testing.T) {
	s, token, st := cacheRefreshFixture(t)
	var lookups, issued atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if lookups.Add(1) == 1 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(api.Close)
	s.gh = newTestServerWithoutLoops(t, s.store, api.URL, &fakeSandbox{}, 1).gh
	s.cacheSTS = successfulCacheTransport(t, &issued, nil)
	if w := requestCacheCredentials(s, token); w.Code != 403 || w.Header().Get("Retry-After") != "" {
		t.Fatal("ordinary GitHub denial must not be retryable")
	}
	if w := requestCacheCredentials(s, token); w.Code != 503 {
		t.Fatal(w.Code)
	}
	st.AssignedJobID = 999
	if err := s.store.WriteState(st); err != nil {
		t.Fatal(err)
	}
	if w := requestCacheCredentials(s, token); w.Code != 403 || lookups.Load() != 2 || issued.Load() != 0 {
		t.Fatal("backoff masked revoked grant or issued credentials")
	}
}

func TestCacheGrantRequiresMatchingAssignment(t *testing.T) {
	for _, body := range []string{`{"id":701,"status":"in_progress","runner_name":"e2b-refresh"}`, `{"id":700,"status":"in_progress","runner_name":"other"}`, `{"id":700,"status":"completed","runner_name":"e2b-refresh"}`, `{}`} {
		s, token, _ := cacheRefreshFixture(t)
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
		t.Cleanup(api.Close)
		s.gh = newTestServerWithoutLoops(t, s.store, api.URL, &fakeSandbox{}, 1).gh
		var calls atomic.Int32
		s.cacheSTS = successfulCacheTransport(t, &calls, nil)
		if w := requestCacheCredentials(s, token); w.Code != 403 || calls.Load() != 0 {
			t.Fatal("accepted mismatched assignment", body, w.Code)
		}
	}
	s, token, st := cacheRefreshFixture(t)
	var calls atomic.Int32
	s.cacheSTS = successfulCacheTransport(t, &calls, nil)
	if w := requestCacheCredentials(s, token); w.Code != 200 {
		t.Fatal(w.Code)
	}
	st.AssignedJobID = 999
	if err := s.store.WriteState(st); err != nil {
		t.Fatal(err)
	}
	if w := requestCacheCredentials(s, token); w.Code != 403 || calls.Load() != 1 {
		t.Fatal("reused credentials after mismatch")
	}
}

func TestCacheJobEnvironmentScopesAndLineSafety(t *testing.T) {
	storage := &cacheS3{bucket: "bucket", region: "region", endpoint: "https://s3.test"}
	grant := cacheRefreshGrant{BasePrefix: "cache/o/r", ReadScopes: []string{"scopes/pr-7", "scopes/main"}}
	credentials := CacheSTSCredentials{AccessKeyID: "key", SecretAccessKey: "secret", SessionToken: "session=="}
	for _, scope := range []string{"", "scopes/pr-7"} {
		grant.WriteScope = scope
		env, err := cacheJobEnvironment(storage, grant, credentials, "https://runner.test/cache/credentials", "cap")
		if err != nil || !strings.Contains(env, `RUNS_ON_S3_CACHE_READ_PREFIXES=["cache/o/r/scopes/pr-7","cache/o/r/scopes/main"]`) || strings.Contains(env, "RUNS_ON_S3_CACHE_WRITE_PREFIX=") != (scope != "") || !strings.Contains(env, "RUNS_ON_S3_SESSION_TOKEN=session==\n") || strings.Contains("\n"+env, "\nAWS_") {
			t.Fatal("unexpected cache environment")
		}
	}
	storage.bucket = "bucket\nOTHER=value"
	if env, err := cacheJobEnvironment(storage, grant, credentials, "endpoint", "cap"); err == nil || env != "" {
		t.Fatal("accepted multiline environment")
	}
}

func crossCacheFixture(t *testing.T, repo string, installation, run, attempt int64, handler http.HandlerFunc) (*Server, string, state.RunnerState) {
	t.Helper()
	s, token, st := cacheRefreshFixture(t)
	_, _, err := s.store.CreateRequest(state.RunnerRequest{ID: "701", JobID: 701, RunnerName: "e2b-701", GitHubInstallationID: installation, RepositoryFullName: repo}, []byte(fmt.Sprintf(`{"workflow_job":{"run_id":%d,"run_attempt":%d}}`, run, attempt)))
	if err != nil {
		t.Fatal(err)
	}
	api := httptest.NewServer(handler)
	t.Cleanup(api.Close)
	s.gh = newTestServerWithoutLoops(t, s.store, api.URL, &fakeSandbox{}, 1).gh
	st.AssignedJobID = 701
	if err := s.store.WriteState(st); err != nil {
		t.Fatal(err)
	}
	st, err = s.store.ReadState(st.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s, token, st
}

const assignedCacheJob = `{"id":701,"run_id":42,"run_attempt":1,"status":"in_progress","runner_name":"e2b-refresh"}`

func TestCacheSiblingBootstrapAndRefresh(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(fmt.Sprintf("delayed_webhook=%t", late), func(t *testing.T) {
			var calls, lookups atomic.Int32
			original := make(chan struct{}, 1)
			s, token, st := crossCacheFixture(t, "owner/repo", 17, 42, 1, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/owner/repo/actions/jobs/700":
					original <- struct{}{}
					fmt.Fprint(w, `{"id":700,"status":"in_progress","runner_name":"e2b-701"}`)
				case "/repos/owner/repo/actions/jobs/701":
					lookups.Add(1)
					fmt.Fprint(w, assignedCacheJob)
				default:
					http.NotFound(w, r)
				}
			})
			s.cacheSTS = successfulCacheTransport(t, &calls, nil)
			if late {
				pending := st
				pending.AssignedJobID = 0
				if err := s.store.WriteState(pending); err != nil {
					t.Fatal(err)
				}
				st, err := s.store.ReadState(pending.ID)
				if err != nil {
					t.Fatal(err)
				}
				st.AssignedJobID = 701
				done := make(chan struct{})
				defer close(done)
				go func() {
					select {
					case <-original:
						if err := s.store.WriteState(st); err != nil {
							t.Error(err)
						}
					case <-done:
					}
				}()
			}
			r := httptest.NewRequest(http.MethodPost, cacheCredentialsPath, nil)
			r.Header.Set("Authorization", "Bearer "+token)
			r.Header.Set("X-Runnerd-Cache-Bootstrap", "1")
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != 200 || !strings.Contains(w.Body.String(), "RUNS_ON_S3_CREDENTIALS_TOKEN="+token) || strings.Contains(w.Body.String(), "RUNS_ON_S3_CACHE_WRITE_PREFIX=") {
				t.Fatalf("bootstrap status=%d", w.Code)
			}
			if requestCacheCredentials(s, token).Code != 200 || calls.Load() != 1 {
				t.Fatal("expected shared credentials")
			}
			expireCacheRefreshEntry(s)
			if requestCacheCredentials(s, token).Code != 200 || calls.Load() != 2 || lookups.Load() != 2 {
				t.Fatal("refresh must verify sibling again")
			}
		})
	}
}

func TestCacheSiblingIsolation(t *testing.T) {
	for _, tc := range []struct {
		name, repo                 string
		installation, run, attempt int64
		body                       string
	}{
		{"installation", "owner/repo", 18, 42, 1, assignedCacheJob},
		{"repository", "owner/other", 17, 42, 1, assignedCacheJob},
		{"run", "owner/repo", 17, 43, 1, assignedCacheJob},
		{"rerun", "owner/repo", 17, 42, 2, assignedCacheJob},
		{"missing attempt", "owner/repo", 17, 42, 0, assignedCacheJob},
		{"github run", "owner/repo", 17, 42, 1, strings.Replace(assignedCacheJob, "42", "43", 1)},
		{"github attempt", "owner/repo", 17, 42, 1, strings.Replace(assignedCacheJob, `"run_attempt":1`, `"run_attempt":2`, 1)},
		{"github job", "owner/repo", 17, 42, 1, strings.Replace(assignedCacheJob, "701", "702", 1)},
		{"github runner", "owner/repo", 17, 42, 1, strings.Replace(assignedCacheJob, "e2b-refresh", "other", 1)},
		{"completed", "owner/repo", 17, 42, 1, strings.Replace(assignedCacheJob, "in_progress", "completed", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, token, _ := crossCacheFixture(t, tc.repo, tc.installation, tc.run, tc.attempt, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, tc.body) })
			var calls atomic.Int32
			s.cacheSTS = successfulCacheTransport(t, &calls, nil)
			if w := requestCacheCredentials(s, token); w.Code != 403 || calls.Load() != 0 {
				t.Fatalf("status=%d issued=%d", w.Code, calls.Load())
			}
		})
	}
}

func TestCacheSiblingAssignmentChange(t *testing.T) {
	for _, during := range []bool{false, true} {
		t.Run(fmt.Sprintf("during_sts=%t", during), func(t *testing.T) {
			s, token, st := crossCacheFixture(t, "owner/repo", 17, 42, 1, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, assignedCacheJob) })
			var calls atomic.Int32
			change := func() {
				st.AssignedJobID = 700
				if err := s.store.WriteState(st); err != nil {
					t.Error(err)
				}
			}
			if during {
				s.cacheSTS = successfulCacheTransport(t, &calls, change)
			} else {
				s.cacheSTS = successfulCacheTransport(t, &calls, nil)
				if requestCacheCredentials(s, token).Code != 200 {
					t.Fatal("expected initial grant")
				}
				change()
			}
			if w := requestCacheCredentials(s, token); w.Code != 403 || calls.Load() != 1 || strings.Contains(w.Body.String(), "sts-token") {
				t.Fatal("returned stale credentials")
			}
		})
	}
}

func TestCacheSiblingLegacyGrantRemainsOriginalOnly(t *testing.T) {
	s, _, st := crossCacheFixture(t, "owner/repo", 17, 42, 1, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/owner/repo/actions/jobs/701" {
			fmt.Fprint(w, assignedCacheJob)
			return
		}
		fmt.Fprint(w, `{"id":700,"status":"in_progress","runner_name":"e2b-refresh"}`)
	})
	req, err := s.store.ReadRequest(st.ID)
	if err != nil {
		t.Fatal(err)
	}
	storage, err := s.cacheStorageForInstallation(t.Context(), 17, st.SandboxAPIURL)
	if err != nil {
		t.Fatal(err)
	}
	// A pre-upgrade capability omits both run fields even when the database has them.
	legacy := st
	legacy.WorkflowRunID, legacy.WorkflowRunAttempt = 0, 0
	_, token, err := s.issueCacheRefresh(req, legacy, storage, cacheScopeDecision{ReadScopes: []string{"scopes/pr-7"}})
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	s.cacheSTS = successfulCacheTransport(t, &calls, nil)
	if requestCacheCredentials(s, token).Code != 403 || calls.Load() != 0 {
		t.Fatal("legacy grant authorized a different job")
	}
	st.AssignedJobID = 700
	if err := s.store.WriteState(st); err != nil {
		t.Fatal(err)
	}
	if requestCacheCredentials(s, token).Code != 200 || calls.Load() != 1 {
		t.Fatal("legacy grant failed for original job")
	}
}

// Model delivery of in_progress before the sibling's queued record is visible.
type delayedCacheJobStore struct {
	state.Store
	hideAssignment             bool
	requestReads, siblingReads atomic.Int32
}

func (s *delayedCacheJobStore) ReadState(id string) (state.RunnerState, error) {
	if id == "701" && s.siblingReads.Add(1) == 1 {
		return state.RunnerState{}, state.ErrNotFound
	}
	st, err := s.Store.ReadState(id)
	if id == "refresh" && s.requestReads.Add(1) == 1 && s.hideAssignment {
		st.AssignedJobID = 0
	}
	return st, err
}

func TestCacheSiblingRecordOrdering(t *testing.T) {
	for _, tc := range []struct {
		name          string
		late, refresh bool
		installation  int64
		status        int
	}{
		{"missing at bootstrap", false, false, 17, 200},
		{"missing after original lookup", true, false, 17, 200},
		{"different installation", false, false, 18, 403},
		{"refresh never waits", false, true, 17, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var issued, lookups atomic.Int32
			s, token, _ := crossCacheFixture(t, "owner/repo", tc.installation, 42, 1, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/repos/owner/repo/actions/jobs/700" {
					fmt.Fprint(w, `{"id":700,"status":"in_progress","runner_name":"other"}`)
					return
				}
				lookups.Add(1)
				fmt.Fprint(w, assignedCacheJob)
			})
			store := &delayedCacheJobStore{Store: s.store, hideAssignment: tc.late}
			s.store = store
			s.cacheSTS = successfulCacheTransport(t, &issued, nil)
			r := httptest.NewRequest(http.MethodPost, cacheCredentialsPath, nil)
			r.Header.Set("Authorization", "Bearer "+token)
			if !tc.refresh {
				r.Header.Set("X-Runnerd-Cache-Bootstrap", "1")
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status=%d want=%d", w.Code, tc.status)
			}
			if tc.status == 403 && (issued.Load() != 0 || lookups.Load() != 0) {
				t.Fatal("unverified sibling reached provider")
			}
			if tc.status == 200 && (issued.Load() != 1 || lookups.Load() != 1) {
				t.Fatal("expected a single verified issuance")
			}
			if tc.refresh && store.siblingReads.Load() != 1 {
				t.Fatal("refresh retried missing record")
			}
		})
	}
}

func TestCacheSiblingBootstrapBudget(t *testing.T) {
	// Use a short budget to exercise both lookups without a 20s wall-clock test.
	s, token, _ := crossCacheFixture(t, "owner/repo", 17, 42, 1, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/owner/repo/actions/jobs/700" {
			time.Sleep(100 * time.Millisecond)
			fmt.Fprint(w, `{"id":700,"status":"in_progress","runner_name":"other"}`)
			return
		}
		fmt.Fprint(w, assignedCacheJob)
	})
	s.store = &delayedCacheJobStore{Store: s.store, hideAssignment: true}
	plaintext, err := decryptSecret(token, s.cacheRefreshKey())
	if err != nil {
		t.Fatal(err)
	}
	var grant cacheRefreshGrant
	if err := json.Unmarshal([]byte(plaintext), &grant); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	var calls atomic.Int32
	transport := successfulCacheTransport(t, &calls, nil).Transport
	s.cacheSTS = &http.Client{Transport: profileValidationTransportFunc(func(r *http.Request) (*http.Response, error) {
		if d, ok := r.Context().Deadline(); !ok || d.After(deadline) {
			t.Error("switching jobs reset the bootstrap budget")
		}
		return transport.RoundTrip(r)
	})}
	assignment, _, err := s.resolveCacheCredentials(t.Context(), grant, plaintext, deadline)
	if err != nil || assignment.jobID != 701 {
		t.Fatalf("expected verified sibling after slow original lookup: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatal("expected one STS call for the verified sibling")
	}
}

// Hold back the in_progress webhook until after the former three-second cutoff.
type lateCacheAssignmentStore struct {
	state.Store
	visibleAt time.Time
}

func (s *lateCacheAssignmentStore) ReadState(id string) (state.RunnerState, error) {
	st, err := s.Store.ReadState(id)
	if id == "refresh" && time.Now().Before(s.visibleAt) {
		st.AssignedJobID = 0
	}
	return st, err
}

func TestCacheSiblingLateConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name         string
		original     bool
		installation int64
		want         int
	}{
		{"original", true, 17, 200},
		{"sibling", false, 17, 200},
		{"foreign installation", false, 18, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var issued, original, sibling atomic.Int32
			s, token, st := crossCacheFixture(t, "owner/repo", tc.installation, 42, 1, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/repos/owner/repo/actions/jobs/700" {
					n := original.Add(1)
					if !tc.original {
						fmt.Fprint(w, `{"id":700,"status":"in_progress","runner_name":"other"}`)
						return
					}
					if n <= 4 {
						fmt.Fprint(w, `{"id":700,"status":"queued"}`)
						return
					}
					fmt.Fprint(w, `{"id":700,"status":"in_progress","runner_name":"e2b-refresh"}`)
					return
				}
				sibling.Add(1)
				fmt.Fprint(w, assignedCacheJob)
			})
			if tc.original {
				st.AssignedJobID = 700
				if err := s.store.WriteState(st); err != nil {
					t.Fatal(err)
				}
			}
			s.store = &lateCacheAssignmentStore{Store: s.store, visibleAt: time.Now().Add(3600 * time.Millisecond)}
			s.cacheSTS = successfulCacheTransport(t, &issued, nil)
			r := httptest.NewRequest(http.MethodPost, cacheCredentialsPath, nil)
			r.Header.Set("Authorization", "Bearer "+token)
			r.Header.Set("X-Runnerd-Cache-Bootstrap", "1")
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status=%d want=%d", w.Code, tc.want)
			}
			if tc.want == 403 && (issued.Load() != 0 || sibling.Load() != 0) {
				t.Fatal("foreign job reached provider")
			}
			if tc.want == 200 && issued.Load() != 1 {
				t.Fatal("expected one issuance")
			}
			if !tc.original && original.Load() != 1 {
				t.Fatal("repolled a job running elsewhere")
			}
		})
	}
}

func TestCacheSiblingWaitStopsAtDeadlineOrRevocation(t *testing.T) {
	for _, stop := range []bool{false, true} {
		t.Run(fmt.Sprintf("stop=%t", stop), func(t *testing.T) {
			var calls, lookups atomic.Int32
			s, token, st := cacheRefreshFixture(t)
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				lookups.Add(1)
				if stop {
					st.ManualStopRequested = true
					if err := s.store.WriteState(st); err != nil {
						t.Error(err)
					}
				}
				fmt.Fprint(w, `{"id":700,"status":"in_progress","runner_name":"other"}`)
			}))
			t.Cleanup(api.Close)
			s.gh = newTestServerWithoutLoops(t, s.store, api.URL, &fakeSandbox{}, 1).gh
			s.cacheSTS = successfulCacheTransport(t, &calls, nil)
			plaintext, err := decryptSecret(token, s.cacheRefreshKey())
			if err != nil {
				t.Fatal(err)
			}
			var grant cacheRefreshGrant
			if err := json.Unmarshal([]byte(plaintext), &grant); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(750 * time.Millisecond)
			assignment, creds, err := s.resolveCacheCredentials(t.Context(), grant, plaintext, deadline)
			if err != state.ErrConflict || assignment != nil || creds.SessionToken != "" || calls.Load() != 0 || lookups.Load() != 1 {
				t.Fatal("issued or retried without confirmed assignment")
			}
			if stop && time.Now().After(deadline) {
				t.Fatal("waited through revocation")
			}
			if !stop && time.Now().Before(deadline) {
				t.Fatal("gave up before deadline")
			}
		})
	}
}
