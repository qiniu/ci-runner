package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/qiniu/ci-runner/internal/state"
)

func TestAdminCacheDefault(t *testing.T) {
	s, _, st := cacheRefreshFixture(t)
	const url = "/admin/api/cache-service-default"
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(method, url, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s without auth: %d", method, rec.Code)
		}
	}
	owners := []state.GitHubInstallationAccount{
		{GitHubAccountID: 11, AccountType: "user", AccountLogin: "alice"},
		{GitHubAccountID: 12, AccountType: "organization", AccountLogin: "acme"},
		{GitHubAccountID: 13, AccountType: "user", AccountLogin: "other"},
	}
	for i, a := range owners {
		if _, err := s.store.UpsertGitHubInstallationOwner(int64(17+i), a); err != nil {
			t.Fatal(err)
		}
	}
	setSandbox := func(apiURL string) {
		t.Helper()
		if _, err := s.store.UpsertSandboxServiceDefault(state.SandboxServiceDefault{APIURL: apiURL}); err != nil {
			t.Fatal(err)
		}
	}
	setSandbox(st.SandboxAPIURL)
	input := map[string]any{"enabled": true, "bucket": "team-cache", "audience_mode": "selected", "audiences": owners[:2], "access_key_id": "fixture-ak"}
	call := func(method string, want int) string {
		t.Helper()
		raw, _ := json.Marshal(input)
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, adminRequest(method, url, strings.NewReader(string(raw))))
		body := rec.Body.String()
		if rec.Code != want || strings.Contains(body, "fixture-") {
			t.Fatalf("%s status %d: %s", method, rec.Code, body)
		}
		var result struct {
			Revision string `json:"revision"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Revision
	}
	input["revision"] = call("GET", 200)
	call("PUT", 400)
	input["secret_access_key"] = "fixture-sk"
	input["region"] = "us-north-1"
	call("PUT", 400)
	delete(input, "region")
	input["endpoint"] = "https://override.example.test"
	call("PUT", 400)
	delete(input, "endpoint")
	rev := call("PUT", 200)
	if rev == "" || call("GET", 200) != rev {
		t.Fatal("missing saved revision")
	}
	call("PUT", 409)
	secret, err := s.store.GetAccountSecret(state.CacheDefaultScope, 1, state.CacheDefaultKey)
	if err != nil || strings.Contains(secret.EncryptedValue, "fixture-") {
		t.Fatal("expected encrypted storage")
	}
	events, err := s.store.ListAuditEvents(10)
	raw, _ := json.Marshal(events)
	if err != nil || !strings.Contains(string(raw), "cache_default.configure") || strings.Contains(string(raw), "fixture-") {
		t.Fatalf("unsafe or absent audit: %s", raw)
	}
	resolve := func(id int64, apiURL, bucket string) *cacheS3 {
		t.Helper()
		storage, err := s.cacheStorageForInstallation(context.Background(), id, apiURL)
		if bucket == "" && errors.Is(err, state.ErrCacheServiceNotConfigured) {
			return nil
		}
		if err != nil || storage.bucket != bucket {
			t.Fatalf("id %d expected bucket %q, err %v", id, bucket, err)
		}
		return storage
	}
	resolve(17, st.SandboxAPIURL, "cache-bucket")
	resolve(19, st.SandboxAPIURL, "")
	resolve(18, "https://unmapped.example.test", "")
	org := resolve(18, st.SandboxAPIURL, "team-cache")
	if org.prefix != "gh-actions-cache/installations/18" {
		t.Fatal(org.prefix)
	}
	if err := s.store.DeleteAccountPreference("github_installation", 17, "cache", "s3"); err != nil {
		t.Fatal(err)
	}
	user := resolve(17, st.SandboxAPIURL, "team-cache")
	if user.prefix == org.prefix {
		t.Fatal("shared installation prefix")
	}
	req, _ := s.store.ReadRequest(st.ID)
	_, token, err := s.issueCacheRefresh(req, st, user, cacheScopeDecision{ReadScopes: []string{"scopes/branch-main"}})
	if err != nil {
		t.Fatal(err)
	}
	delete(input, "access_key_id")
	delete(input, "secret_access_key")
	input["revision"] = rev
	input["audiences"] = owners[1:2]
	input["revision"] = call("PUT", 200)
	if response := requestCacheCredentials(s, token); response.Code != 403 {
		t.Fatalf("revoked refresh: %d", response.Code)
	}
	if resolve(18, st.SandboxAPIURL, "team-cache").secretKey != "fixture-sk" {
		t.Fatal("key lost")
	}
	input["audience_mode"] = "all"
	input["revision"] = call("PUT", 200)
	resolve(19, st.SandboxAPIURL, "team-cache")
	const usURL = "https://us-south-1-sandbox.qiniuapi.com"
	setSandbox(usURL)
	resolve(18, st.SandboxAPIURL, "")
	resolve(18, usURL, "")
	call("PUT", 409)
	input["revision"] = call("GET", 200)
	call("PUT", 400)
	input["confirm_region"] = true
	input["revision"] = call("PUT", 200)
	moved := resolve(18, usURL, "team-cache")
	if moved.region != "us-north-1" || moved.endpoint != "https://s3-us-north-1.qiniucs.com" {
		t.Fatal("wrong Sandbox mapping")
	}
	resolve(18, st.SandboxAPIURL, "")
	for i, entry := range s.cfg.SandboxRegions {
		if entry.SandboxAPIURL == usURL {
			s.cfg.SandboxRegions[i].S3Endpoint = "new-s3.example.test"
		}
	}
	if resolve(18, usURL, "team-cache").endpoint != "https://new-s3.example.test" {
		t.Fatal("endpoint did not follow mapping")
	}
	call("PUT", 409)
	setSandbox("https://unmapped.example.test")
	resolve(18, usURL, "")
	input["revision"] = call("GET", 200)
	call("PUT", 400)
	input["enabled"] = false
	input["revision"] = call("PUT", 200)
	resolve(18, st.SandboxAPIURL, "")
	call("DELETE", 200)
	call("PUT", 409)
	if _, saved, err := s.readCacheDefault(); err != nil || saved != "" {
		t.Fatal("default not deleted")
	}
}

func TestCacheSourceInAccountAndOrganizationPreferences(t *testing.T) {
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/memberships/orgs" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"state":"active","role":"admin","organization":{"id":200,"login":"acme"}}]`))
	}))
	defer gh.Close()
	store := state.New(t.TempDir())
	s := newTestServerWithoutLoops(t, store, gh.URL, &fakeSandbox{}, 1)
	account, _, err := store.EnsureAccountForOAuthIdentity(state.OAuthIdentity{OAuthProvider: "github", OAuthSubject: "100", OAuthLogin: "alice"}, "user")
	if err != nil {
		t.Fatal(err)
	}
	saveTestGitHubOAuthToken(t, store, account.ID, s.cfg.AuthEncryptionKey.Value(), "user-token")
	org, err := store.UpsertGitHubInstallation(state.GitHubInstallation{AccountID: account.ID, InstallationID: 987, GitHubAccountID: 200, AccountType: "organization", AccountLogin: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	key, err := encryptSecret("sandbox-secret", s.cfg.AuthEncryptionKey.Value())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.UpsertSandboxServiceDefault(state.SandboxServiceDefault{Enabled: true, AudienceMode: "all", APIURL: "https://cn-yangzhou-1-sandbox.qiniuapi.com", APIKeyEncrypted: key}); err != nil {
		t.Fatal(err)
	}
	owners := []state.GitHubInstallationAccount{{GitHubAccountID: 100, AccountType: "user"}, {GitHubAccountID: 200, AccountType: "organization"}}
	previous := ""
	setDefault := func(audiences []state.GitHubInstallationAccount) {
		t.Helper()
		raw, err := json.Marshal(cacheDefaultSnapshot{cacheDefaultSettings: cacheDefaultSettings{Enabled: true, AudienceMode: "selected", Audiences: audiences, Bucket: "platform-private", Prefix: "platform-prefix"}, Region: "cn-east-1", AccessKey: "platform-ak", SecretKey: "platform-sk"})
		if err != nil {
			t.Fatal(err)
		}
		next, err := encryptSecret(string(raw), s.cfg.AuthEncryptionKey.Value())
		if err != nil {
			t.Fatal(err)
		}
		if err := store.CompareAndSwapCacheDefault(previous, next); err != nil {
			t.Fatal(err)
		}
		previous = next
	}
	setDefault(owners)
	for _, query := range []string{"", "?installation_id=" + strconv.FormatInt(org.ID, 10)} {
		check := func(method, path, body, want string) {
			t.Helper()
			req := httptest.NewRequest(method, "/user/preferences"+path+query, strings.NewReader(body))
			req.AddCookie(testSessionCookie("100", "alice", "user"))
			rec := httptest.NewRecorder()
			s.ServeHTTP(rec, req)
			var prefs accountPreferencesResponse
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &prefs) != nil || prefs.Cache.ResolvedSource != want || prefs.Cache.Configured != (want == "custom") || strings.Contains(rec.Body.String(), "platform-") || strings.Contains(rec.Body.String(), "private-key") {
				t.Fatalf("%s %s%s expected %s, got %d %s", method, path, query, want, rec.Code, rec.Body.String())
			}
			if want != "custom" && (prefs.Cache.Bucket != "" || prefs.Cache.Prefix != "" || prefs.Cache.UpdatedAt != "") {
				t.Fatal("default metadata exposed")
			}
		}
		check("GET", "", "", "admin_default")
		check("PUT", "/cache", `{"bucket":"own-cache","access_key_id":"private-key","secret_access_key":"private-key"}`, "custom")
		check("DELETE", "/cache", "", "admin_default")
		check("PUT", "/sandbox", `{"mode":"custom","api_url":"https://us-south-1-sandbox.qiniuapi.com","api_key":"private-key"}`, "region_mismatch")
		setDefault([]state.GitHubInstallationAccount{{GitHubAccountID: 300, AccountType: "user"}})
		check("GET", "", "", "none")
		setDefault(owners)
	}
}

func TestUnreadableCacheDefaultRecovery(t *testing.T) {
	for _, method := range []string{"PUT", "DELETE"} {
		t.Run(method, func(t *testing.T) {
			s, _, st := cacheRefreshFixture(t)
			if _, err := s.store.UpsertSandboxServiceDefault(state.SandboxServiceDefault{APIURL: st.SandboxAPIURL}); err != nil {
				t.Fatal(err)
			}
			if err := s.store.CompareAndSwapCacheDefault("", "broken-ciphertext"); err != nil {
				t.Fatal(err)
			}
			prefs, err := s.fillCachePreferenceResponse(context.Background(), accountPreferencesResponse{}, accountPreferenceScope{Type: state.AccountScopeTypeGitHubInstall, ID: 19}, st.SandboxAPIURL)
			if err != nil || prefs.Cache.ResolvedSource != "none" {
				t.Fatal("broken default blocked preferences", err)
			}
			call := func(method, body string, status int) string {
				t.Helper()
				rec := httptest.NewRecorder()
				s.ServeHTTP(rec, adminRequest(method, "/admin/api/cache-service-default", strings.NewReader(body)))
				if rec.Code != status || strings.Contains(rec.Body.String(), "broken-ciphertext") || strings.Contains(rec.Body.String(), "replacement-key") {
					t.Fatalf("unexpected recovery response %d", rec.Code)
				}
				return rec.Body.String()
			}
			var view struct {
				Revision               string
				Configured, Unreadable bool
			}
			if err := json.Unmarshal([]byte(call("GET", "", 200)), &view); err != nil || view.Revision == "" || view.Configured || !view.Unreadable {
				t.Fatal("expected redacted recovery form")
			}
			body := `{"revision":"` + view.Revision + `"`
			call("PUT", body+`,"bucket":"replacement","audience_mode":"all"}`, 400)
			if method == "PUT" {
				body += `,"bucket":"replacement","audience_mode":"all","access_key_id":"replacement-key","secret_access_key":"replacement-key"`
			}
			call(method, body+"}", 200)
			call("DELETE", body+"}", 409)
			current, _, err := s.readCacheDefault()
			if err != nil || (current.Bucket == "replacement") != (method == "PUT") {
				t.Fatal("recovery failed", err)
			}
		})
	}
}

func TestPersonalCacheSourceUsesRuntimePrecedence(t *testing.T) {
	s, _, st := cacheRefreshFixture(t)
	account, _, err := s.store.EnsureAccountForOAuthIdentity(state.OAuthIdentity{OAuthProvider: "github", OAuthSubject: "100", OAuthLogin: "alice"}, "user")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.UpsertGitHubInstallation(state.GitHubInstallation{AccountID: account.ID, InstallationID: 17, AccountType: "user", GitHubAccountID: 100, AccountLogin: "renamed"}); err != nil {
		t.Fatal(err)
	}
	scope := accountPreferenceScope{Type: state.AccountScopeTypeAccount, ID: account.ID}
	check := func(source, bucket string) {
		t.Helper()
		prefs, err := s.fillCachePreferenceResponse(context.Background(), accountPreferencesResponse{}, scope, st.SandboxAPIURL)
		if err != nil || prefs.Cache.ResolvedSource != source || prefs.Cache.Bucket != bucket || prefs.Cache.Configured != (bucket != "") {
			t.Fatalf("unexpected preference %+v %v", prefs.Cache, err)
		}
	}
	check("installation", "")
	encrypted, err := encryptSecret("personal-key", s.cfg.AuthEncryptionKey.Value())
	if err != nil {
		t.Fatal(err)
	}
	ak := state.AccountSecret{ScopeType: scope.Type, ScopeID: scope.ID, KeyType: state.AccountSecretTypeCacheAccessKeyID, EncryptedValue: encrypted}
	sk := ak
	sk.KeyType = state.AccountSecretTypeCacheSecretAccessKey
	if _, err := s.store.UpsertAccountPreferenceAndSecrets(state.AccountPreference{ScopeType: scope.Type, ScopeID: scope.ID, Namespace: "cache", Key: "s3", ValueJSON: `{"bucket":"personal-cache"}`}, ak, sk); err != nil {
		t.Fatal(err)
	}
	check("installation", "personal-cache")
	if err := s.store.DeleteAccountPreference("github_installation", 17, "cache", "s3"); err != nil {
		t.Fatal(err)
	}
	check("custom", "personal-cache")
	installation := accountPreferenceScope{Type: state.AccountScopeTypeGitHubInstall, ID: 17}
	prefs, err := s.fillCachePreferenceResponse(context.Background(), accountPreferencesResponse{}, installation, st.SandboxAPIURL)
	if err != nil || prefs.Cache.Configured || prefs.Cache.ResolvedSource != "account" || prefs.Cache.Bucket != "" {
		t.Fatalf("unexpected account fallback %+v %v", prefs.Cache, err)
	}

	ak.EncryptedValue = "broken"
	if _, err := s.store.UpsertAccountSecret(ak); err != nil {
		t.Fatal(err)
	}
	check("unavailable", "personal-cache")
}
