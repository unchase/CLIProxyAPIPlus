package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v6/internal/api/handlers/management"
	coreauth "github.com/router-for-me/CLIProxyAPI/v6/sdk/cliproxy/auth"
)

type oauthQuotaUIResponse struct {
	Provider  string          `json:"provider"`
	Account   string          `json:"account"`
	AuthID    string          `json:"auth_id"`
	AuthIndex string          `json:"auth_index"`
	Format    string          `json:"format"`
	Data      json.RawMessage `json:"data"`
}

type oauthQuotaUIGenericData struct {
	Quota       coreauth.QuotaState            `json:"quota"`
	ModelQuotas map[string]coreauth.QuotaState `json:"model_quotas"`
}

func setupOAuthQuotaUIRouter(h *management.Handler) *gin.Engine {
	r := gin.New()
	mgmt := r.Group("/v0/management")
	{
		mgmt.GET("/oauth-quota/ui", h.GetOAuthQuotaUI)
	}
	return r
}

func TestGetOAuthQuotaUI_GithubCopilot(t *testing.T) {
	gin.SetMode(gin.TestMode)

	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/copilot_internal/user" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"copilot_plan":"individual","quota_snapshots":{"chat":{"entitlement":0,"quota_remaining":0,"remaining":0,"percent_remaining":100,"quota_id":"chat","unlimited":true}}}`))
	}))
	defer proxy.Close()

	restore := management.SetCopilotQuotaURLForTest(proxy.URL + "/copilot_internal/user")
	defer restore()

	manager := coreauth.NewManager(nil, nil, nil)
	auth := &coreauth.Auth{
		ID:       "copilot-1",
		Provider: "github-copilot",
		Metadata: map[string]any{
			"username":     "octo",
			"access_token": "token-1",
		},
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaUIRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota/ui?provider=github-copilot&account=octo", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var resp oauthQuotaUIResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Format != "github-copilot" {
		t.Fatalf("expected format github-copilot, got %q", resp.Format)
	}
	if resp.AuthID == "" || resp.AuthIndex == "" {
		t.Fatalf("expected auth identifiers to be set")
	}

	var payload map[string]any
	if err := json.Unmarshal(resp.Data, &payload); err != nil {
		t.Fatalf("unmarshal data: %v", err)
	}
	if _, ok := payload["quota_snapshots"]; !ok {
		t.Fatalf("expected quota_snapshots in response")
	}
}

func TestGetOAuthQuotaUI_GenericFallback(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	auth := &coreauth.Auth{
		ID:       "qwen-1",
		Provider: "qwen",
		Metadata: map[string]any{
			"email": "qwen@example.com",
		},
		Quota: coreauth.QuotaState{
			Exceeded: true,
			Reason:   "quota",
		},
		ModelStates: map[string]*coreauth.ModelState{
			"qwen-1": {Quota: coreauth.QuotaState{Exceeded: true, Reason: "rate"}},
		},
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaUIRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota/ui?provider=qwen&account=qwen@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}

	var resp oauthQuotaUIResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Format != "qwen" {
		t.Fatalf("expected format qwen, got %q", resp.Format)
	}

	var data oauthQuotaUIGenericData
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		t.Fatalf("unmarshal data: %v", err)
	}
	if !data.Quota.Exceeded || data.Quota.Reason != "quota" {
		t.Fatalf("unexpected quota: %#v", data.Quota)
	}
	if _, ok := data.ModelQuotas["qwen-1"]; !ok {
		t.Fatalf("expected model quota entry")
	}
}

func TestGetOAuthQuotaUI_MissingParams(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaUIRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota/ui?provider=qwen", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func TestGetOAuthQuotaUI_NotFound(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	auth := &coreauth.Auth{
		ID:       "qwen-1",
		Provider: "qwen",
		Metadata: map[string]any{"email": "qwen@example.com"},
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaUIRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota/ui?provider=qwen&account=missing@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, w.Code, w.Body.String())
	}
}

func TestGetOAuthQuotaUI_MultipleMatches(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	for i := 0; i < 2; i++ {
		auth := &coreauth.Auth{
			ID:       fmt.Sprintf("copilot-dup-%d", i),
			Provider: "github-copilot",
			Metadata: map[string]any{"username": "dup"},
		}
		if _, err := manager.Register(context.Background(), auth); err != nil {
			t.Fatalf("register auth: %v", err)
		}
	}

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaUIRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota/ui?provider=copilot&account=dup", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d: %s", http.StatusConflict, w.Code, w.Body.String())
	}
}

func TestGetOAuthQuotaUI_ManagerUnavailable(t *testing.T) {
	h := &management.Handler{}
	r := setupOAuthQuotaUIRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota/ui?provider=qwen&account=qwen@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status %d, got %d: %s", http.StatusServiceUnavailable, w.Code, w.Body.String())
	}
}

func TestGetOAuthQuotaUI_GeminiCliMissingProjectID(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	auth := &coreauth.Auth{
		ID:       "gemini-cli-1",
		Provider: "gemini-cli",
		Metadata: map[string]any{"email": "cli@example.com"},
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaUIRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota/ui?provider=gemini-cli&account=cli@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func TestGetOAuthQuotaUI_CopilotUpstreamError(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	}))
	defer proxy.Close()

	restore := management.SetCopilotQuotaURLForTest(proxy.URL)
	defer restore()

	manager := coreauth.NewManager(nil, nil, nil)
	auth := &coreauth.Auth{
		ID:       "copilot-1",
		Provider: "github-copilot",
		Metadata: map[string]any{
			"username":     "octo",
			"access_token": "token-1",
		},
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaUIRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota/ui?provider=github-copilot&account=octo", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d: %s", http.StatusInternalServerError, w.Code, w.Body.String())
	}
}

func TestGetOAuthQuotaUI_CopilotAlias(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"copilot_plan":"individual","quota_snapshots":{}}`))
	}))
	defer proxy.Close()

	restore := management.SetCopilotQuotaURLForTest(proxy.URL)
	defer restore()

	manager := coreauth.NewManager(nil, nil, nil)
	auth := &coreauth.Auth{
		ID:       "copilot-1",
		Provider: "github-copilot",
		Metadata: map[string]any{
			"username":     "octo",
			"access_token": "token-1",
		},
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaUIRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota/ui?provider=copilot&account=octo", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}
}
