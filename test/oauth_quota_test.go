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

type oauthQuotaResponse struct {
	Provider    string                         `json:"provider"`
	Account     string                         `json:"account"`
	AuthID      string                         `json:"auth_id"`
	AuthIndex   string                         `json:"auth_index"`
	Quota       coreauth.QuotaState            `json:"quota"`
	ModelQuotas map[string]coreauth.QuotaState `json:"model_quotas"`
}

type oauthQuotaConflictResponse struct {
	Error       string   `json:"error"`
	AuthIndexes []string `json:"auth_indexes"`
}

func setupOAuthQuotaRouter(h *management.Handler) *gin.Engine {
	r := gin.New()
	mgmt := r.Group("/v0/management")
	{
		mgmt.GET("/oauth-quota", h.GetOAuthQuota)
	}
	return r
}

func registerOAuthAuth(t *testing.T, manager *coreauth.Manager, provider, account string) *coreauth.Auth {
	t.Helper()
	auth := &coreauth.Auth{
		ID:       fmt.Sprintf("%s-%s", provider, account),
		Provider: provider,
		Metadata: map[string]any{
			"email": account,
		},
	}
	if provider == "github-copilot" || provider == "github" {
		auth.Metadata = map[string]any{
			"username": account,
		}
	}
	if provider == "gemini-cli" {
		auth.Metadata = map[string]any{
			"email":      account,
			"project_id": "proj-1",
		}
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}
	return auth
}

func assertOAuthQuotaOK(t *testing.T, w *httptest.ResponseRecorder, expectedProvider, expectedAccount string) oauthQuotaResponse {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
	}
	var resp oauthQuotaResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if resp.Provider != expectedProvider {
		t.Fatalf("expected provider %q, got %q", expectedProvider, resp.Provider)
	}
	if resp.Account != expectedAccount {
		t.Fatalf("expected account %q, got %q", expectedAccount, resp.Account)
	}
	if resp.AuthID == "" || resp.AuthIndex == "" {
		t.Fatalf("expected auth identifiers to be set")
	}
	return resp
}

func TestGetOAuthQuota_GithubCopilot(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	auth := &coreauth.Auth{
		ID:       "auth-1",
		Provider: "github-copilot",
		Metadata: map[string]any{
			"username": "octo",
		},
		Quota: coreauth.QuotaState{
			Exceeded:     true,
			Reason:       "quota",
			BackoffLevel: 2,
		},
		ModelStates: map[string]*coreauth.ModelState{
			"gpt-4": {
				Quota: coreauth.QuotaState{
					Exceeded:     true,
					Reason:       "rate",
					BackoffLevel: 1,
				},
			},
		},
	}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=github&account=octo", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	resp := assertOAuthQuotaOK(t, w, "github-copilot", "octo")
	if !resp.Quota.Exceeded || resp.Quota.Reason != "quota" || resp.Quota.BackoffLevel != 2 {
		t.Fatalf("unexpected quota: %#v", resp.Quota)
	}
	modelQuota, ok := resp.ModelQuotas["gpt-4"]
	if !ok {
		t.Fatalf("expected gpt-4 model quota")
	}
	if !modelQuota.Exceeded || modelQuota.Reason != "rate" || modelQuota.BackoffLevel != 1 {
		t.Fatalf("unexpected model quota: %#v", modelQuota)
	}
}

func TestGetOAuthQuota_MultipleMatches(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	for i := 1; i <= 2; i++ {
		auth := &coreauth.Auth{
			ID:       fmt.Sprintf("auth-%d", i),
			Provider: "github-copilot",
			Metadata: map[string]any{
				"username": "dup",
			},
		}
		if _, err := manager.Register(context.Background(), auth); err != nil {
			t.Fatalf("register auth %d: %v", i, err)
		}
	}

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=copilot&account=dup", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d: %s", http.StatusConflict, w.Code, w.Body.String())
	}

	var resp oauthQuotaConflictResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if resp.Error == "" {
		t.Fatalf("expected error message")
	}
	if len(resp.AuthIndexes) != 2 {
		t.Fatalf("expected 2 auth_indexes, got %d", len(resp.AuthIndexes))
	}
}

func TestGetOAuthQuota_AnthropicAlias(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	registerOAuthAuth(t, manager, "anthropic", "claude@example.com")

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=claude&account=claude@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assertOAuthQuotaOK(t, w, "anthropic", "claude@example.com")
}

func TestGetOAuthQuota_CodexAlias(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	registerOAuthAuth(t, manager, "codex", "openai@example.com")

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=openai&account=openai@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assertOAuthQuotaOK(t, w, "codex", "openai@example.com")
}

func TestGetOAuthQuota_GeminiAlias(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	registerOAuthAuth(t, manager, "gemini", "gemini@example.com")

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=google&account=gemini@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assertOAuthQuotaOK(t, w, "gemini", "gemini@example.com")
}

func TestGetOAuthQuota_IflowAlias(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	registerOAuthAuth(t, manager, "iflow", "iflow@example.com")

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=i-flow&account=iflow@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assertOAuthQuotaOK(t, w, "iflow", "iflow@example.com")
}

func TestGetOAuthQuota_Antigravity(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	registerOAuthAuth(t, manager, "antigravity", "anti@example.com")

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=antigravity&account=anti@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assertOAuthQuotaOK(t, w, "antigravity", "anti@example.com")
}

func TestGetOAuthQuota_Kiro(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	registerOAuthAuth(t, manager, "kiro", "kiro@example.com")

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=kiro&account=kiro@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assertOAuthQuotaOK(t, w, "kiro", "kiro@example.com")
}

func TestGetOAuthQuota_Qwen(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	registerOAuthAuth(t, manager, "qwen", "qwen@example.com")

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=qwen&account=qwen@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assertOAuthQuotaOK(t, w, "qwen", "qwen@example.com")
}

func TestGetOAuthQuota_GeminiCLIAccountMatch(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	registerOAuthAuth(t, manager, "gemini-cli", "cli@example.com")

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=gemini-cli&account=cli@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assertOAuthQuotaOK(t, w, "gemini-cli", "cli@example.com (proj-1)")
}

func TestGetOAuthQuota_MissingParams(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=gemini", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func TestGetOAuthQuota_EmptyAccount(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=gemini&account=%20", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func TestGetOAuthQuota_EmptyProvider(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=%20&account=gemini@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func TestGetOAuthQuota_NotFound(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	registerOAuthAuth(t, manager, "gemini", "gemini@example.com")

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=gemini&account=missing@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, w.Code, w.Body.String())
	}
}

func TestGetOAuthQuota_InvalidProvider(t *testing.T) {
	manager := coreauth.NewManager(nil, nil, nil)
	registerOAuthAuth(t, manager, "gemini", "gemini@example.com")

	h := &management.Handler{}
	h.SetAuthManager(manager)
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=unknown&account=gemini@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, w.Code, w.Body.String())
	}
}

func TestGetOAuthQuota_ManagerUnavailable(t *testing.T) {
	h := &management.Handler{}
	r := setupOAuthQuotaRouter(h)

	req := httptest.NewRequest(http.MethodGet, "/v0/management/oauth-quota?provider=gemini&account=gemini@example.com", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status %d, got %d: %s", http.StatusServiceUnavailable, w.Code, w.Body.String())
	}
}
