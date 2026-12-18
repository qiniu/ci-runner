package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/qiniu/ci-runner/internal/state"
)

type cacheDefaultSettings struct {
	Enabled      bool                              `json:"enabled"`
	Bucket       string                            `json:"bucket"`
	Prefix       string                            `json:"prefix"`
	AudienceMode string                            `json:"audience_mode"`
	Audiences    []state.GitHubInstallationAccount `json:"audiences"`
}

type cacheDefaultSnapshot struct {
	// Region records the last confirmed bucket location, never an endpoint override.
	Region string `json:"region"`
	cacheDefaultSettings
	AccessKey string `json:"access_key_id"`
	SecretKey string `json:"secret_access_key"`
}

var errCacheDefaultUnreadable = errors.New("cannot read cache default")

func (s *Server) readCacheDefault() (cacheDefaultSnapshot, string, error) {
	var current cacheDefaultSnapshot
	secret, err := s.store.GetAccountSecret(state.CacheDefaultScope, 1, state.CacheDefaultKey)
	if errors.Is(err, state.ErrNotFound) {
		current.AudienceMode = "selected"
		return current, "", nil
	}
	if err != nil {
		return current, "", err
	}
	raw, err := decryptSecret(secret.EncryptedValue, s.cfg.AuthEncryptionKey.Value())
	if err != nil || json.Unmarshal([]byte(raw), &current) != nil || current.AccessKey == "" || current.SecretKey == "" || current.Bucket == "" {
		return cacheDefaultSnapshot{cacheDefaultSettings: cacheDefaultSettings{AudienceMode: "selected"}}, secret.EncryptedValue, errCacheDefaultUnreadable
	}
	return current, secret.EncryptedValue, nil
}

var errCacheRegionMismatch = fmt.Errorf("cache region mismatch: %w", state.ErrCacheServiceNotConfigured)

func (s *Server) adminCacheStorage(ctx context.Context, id int64, apiURL string) (*cacheS3, error) {
	storage, err := s.adminCacheForScope(ctx, accountPreferenceScope{Type: state.AccountScopeTypeGitHubInstall, ID: id}, apiURL)
	if err != nil {
		return nil, err
	}
	storage.scope = accountPreferenceScope{Type: state.CacheDefaultScope, ID: id}
	storage.prefix += fmt.Sprintf("/installations/%d", id)
	return storage, nil
}

// Preferences and Jobs share this decision. Only an eligible owner may learn
// that a default exists in another region.
func (s *Server) adminCacheForScope(ctx context.Context, scope accountPreferenceScope, apiURL string) (*cacheS3, error) {
	c, _, err := s.readCacheDefault()
	if errors.Is(err, errCacheDefaultUnreadable) {
		return nil, state.ErrCacheServiceNotConfigured
	}
	if err != nil {
		return nil, err
	}
	if !c.Enabled {
		return nil, state.ErrCacheServiceNotConfigured
	}
	region, endpoint, err := s.adminCacheMapping()
	if err != nil {
		return nil, err
	}
	if region == "" || region != c.Region {
		return nil, state.ErrCacheServiceNotConfigured
	}
	jobRegion, jobEndpoint, ok := s.cacheS3SettingsForSandboxAPIURL(apiURL)
	if !ok || jobRegion == "" || jobEndpoint == "" {
		return nil, state.ErrCacheServiceNotConfigured
	}
	if c.AudienceMode != "all" {
		if c.AudienceMode != "selected" || len(c.Audiences) == 0 {
			return nil, state.ErrCacheServiceNotConfigured
		}
		owner, err := s.sandboxDefaultAudienceOwnerForScope(ctx, scope)
		if err != nil && !errors.Is(err, state.ErrNotFound) {
			return nil, err
		}
		if err != nil || owner.GitHubAccountID <= 0 || !slices.ContainsFunc(c.Audiences, func(a state.GitHubInstallationAccount) bool {
			return a.GitHubAccountID == owner.GitHubAccountID && a.AccountType == owner.AccountType
		}) {
			return nil, state.ErrCacheServiceNotConfigured
		}
	}
	if jobRegion != region {
		return nil, errCacheRegionMismatch
	}
	return newCacheS3(cacheS3Config{Region: region, Endpoint: endpoint, Bucket: c.Bucket, Prefix: c.Prefix, AccessKeyID: c.AccessKey, SecretAccessKey: c.SecretKey})
}

// Only the saved Sandbox location matters here. The cache has its own
// enable switch and audience, independent of the Sandbox fallback policy.
func (s *Server) adminCacheMapping() (string, string, error) {
	sandbox, err := s.store.GetSandboxServiceDefault()
	if errors.Is(err, state.ErrNotFound) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	if strings.TrimSpace(sandbox.APIURL) == "" {
		return "", "", nil
	}
	region, endpoint, ok := s.cacheS3SettingsForSandboxAPIURL(sandbox.APIURL)
	if !ok || region == "" || endpoint == "" {
		return "", "", nil
	}
	return region, endpoint, nil
}

// Bind even the initial form to the mapping the admin actually saw.
func cacheRevision(ciphertext, region, endpoint string) string {
	data, _ := json.Marshal([]string{ciphertext, region, endpoint})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (s *Server) handleAdminCacheDefault(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdminAuth(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	current, previous, err := s.readCacheDefault()
	unreadable := errors.Is(err, errCacheDefaultUnreadable)
	if err != nil && !unreadable {
		writeError(w, http.StatusInternalServerError, "cannot load cache default")
		return
	}
	accounts, err := s.store.ListGitHubInstallationAccounts()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot load GitHub accounts")
		return
	}
	region, endpoint, err := s.adminCacheMapping()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "cannot load Sandbox region")
		return
	}
	if r.Method == http.MethodPut || r.Method == http.MethodDelete {
		var input struct {
			cacheDefaultSettings
			AccessKey     string `json:"access_key_id"`
			SecretKey     string `json:"secret_access_key"`
			ConfirmRegion bool   `json:"confirm_region"`
			Revision      string `json:"revision"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil {
			writeError(w, http.StatusBadRequest, "invalid cache default")
			return
		}
		if input.Revision != cacheRevision(previous, region, endpoint) {
			writeError(w, http.StatusConflict, "cache settings changed, reload before saving")
			return
		}
		next := ""
		action := "cache_default.delete"
		var audit any
		if r.Method == http.MethodPut {
			c := cacheDefaultSnapshot{cacheDefaultSettings: input.cacheDefaultSettings, AccessKey: input.AccessKey, SecretKey: input.SecretKey, Region: region}
			if region == "" || (!unreadable && previous != "" && current.Region != region && !input.ConfirmRegion) {
				// Always permit disabling a saved default without confirming a new location.
				if unreadable || previous == "" || c.Enabled {
					writeError(w, http.StatusBadRequest, "check the Sandbox S3 mapping and confirm the bucket region")
					return
				}
				c.Region = current.Region
			}
			if err := c.validate(current, accounts); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			raw, err := json.Marshal(c)
			// Leave room for encryption and base64 encoding in a MySQL TEXT column.
			if err != nil || len(raw) > 45000 {
				writeError(w, http.StatusBadRequest, "cache configuration too large")
				return
			}
			next, err = encryptSecret(string(raw), s.cfg.AuthEncryptionKey.Value())
			if err != nil {
				writeError(w, http.StatusInternalServerError, "cannot encrypt cache default")
				return
			}
			action = "cache_default.configure"
			audit = map[string]any{"enabled": c.Enabled, "region": c.Region, "audience_mode": c.AudienceMode, "audiences": c.Audiences, "keys_updated": strings.TrimSpace(input.AccessKey) != ""}
			current = c
		} else {
			current = cacheDefaultSnapshot{cacheDefaultSettings: cacheDefaultSettings{AudienceMode: "selected"}}
		}
		session, _ := s.adminSessionFromRequest(r)
		err = s.applyMutationWithAudit("github:"+session.Subject, action, "cache_service_default", "global", audit, func(tx state.Store) error { return tx.CompareAndSwapCacheDefault(previous, next) })
		if errors.Is(err, state.ErrConflict) {
			writeError(w, http.StatusConflict, "cache settings changed, reload before saving")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "cannot save cache default")
			return
		}
		previous = next
		unreadable = false
	}
	writeJSON(w, http.StatusOK, struct {
		cacheDefaultSettings
		Unreadable      bool                              `json:"unreadable"`
		Configured      bool                              `json:"configured"`
		Revision        string                            `json:"revision"`
		Region          string                            `json:"region"`
		Endpoint        string                            `json:"endpoint"`
		ConfirmedRegion string                            `json:"confirmed_region"`
		Accounts        []state.GitHubInstallationAccount `json:"available_accounts"`
	}{current.cacheDefaultSettings, unreadable, previous != "" && !unreadable, cacheRevision(previous, region, endpoint), region, endpoint, current.Region, accounts})
}

func (c *cacheDefaultSnapshot) validate(current cacheDefaultSnapshot, accounts []state.GitHubInstallationAccount) error {
	c.Bucket = strings.TrimSpace(c.Bucket)
	if err := validateCacheBucket(c.Bucket); err != nil {
		return err
	}
	c.Prefix = strings.Trim(strings.TrimSpace(c.Prefix), "/")
	if c.Prefix == "" {
		c.Prefix = "gh-actions-cache"
	}
	if err := validateCachePrefix(c.Prefix); err != nil {
		return err
	}
	c.AccessKey = strings.TrimSpace(c.AccessKey)
	c.SecretKey = strings.TrimSpace(c.SecretKey)
	if c.AccessKey == "" && c.SecretKey == "" {
		c.AccessKey, c.SecretKey = current.AccessKey, current.SecretKey
	}
	if c.AccessKey == "" || c.SecretKey == "" {
		return errors.New("both access key ID and secret access key are required")
	}
	if c.AudienceMode != "all" && c.AudienceMode != "selected" {
		return errors.New("invalid audience mode")
	}
	if c.Enabled && c.AudienceMode == "selected" && len(c.Audiences) == 0 {
		return errors.New("select at least one GitHub account")
	}
	known := map[int64]state.GitHubInstallationAccount{}
	for _, a := range slices.Concat(current.Audiences, accounts) {
		known[a.GitHubAccountID] = a
	}
	for i, item := range c.Audiences {
		a, ok := known[item.GitHubAccountID]
		if !ok || a.GitHubAccountID <= 0 || a.AccountType != item.AccountType {
			return errors.New("invalid or duplicate GitHub account")
		}
		c.Audiences[i] = state.GitHubInstallationAccount{GitHubAccountID: a.GitHubAccountID, AccountType: a.AccountType, AccountLogin: a.AccountLogin}
		delete(known, a.GitHubAccountID)
	}
	return nil
}
