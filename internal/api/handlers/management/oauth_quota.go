package management

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	coreauth "github.com/router-for-me/CLIProxyAPI/v6/sdk/cliproxy/auth"
)

func normalizeOAuthQuotaProvider(provider string) string {
	provider = strings.ToLower(strings.TrimSpace(provider))
	switch provider {
	case "claude":
		return "anthropic"
	case "openai":
		return "codex"
	case "google":
		return "gemini"
	case "i-flow":
		return "iflow"
	case "github", "copilot":
		return "github-copilot"
	default:
		return provider
	}
}

func oauthAccountMatches(actual, requested string) bool {
	if actual == "" || requested == "" {
		return false
	}
	if strings.EqualFold(actual, requested) {
		return true
	}
	if idx := strings.Index(actual, " ("); idx > 0 {
		if strings.EqualFold(strings.TrimSpace(actual[:idx]), requested) {
			return true
		}
	}
	return false
}

// GetOAuthQuota returns quota information for the given provider and OAuth account.
//
// Endpoint:
//
// 	GET /v0/management/oauth-quota?provider=<provider>&account=<oauth_account>
//
// Query Parameters:
//   - provider (required): Provider key, e.g. "github-copilot", "anthropic", "gemini".
//   - account (required): OAuth account identifier (email or username).
func (h *Handler) GetOAuthQuota(c *gin.Context) {
	if h == nil || h.authManager == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "core auth manager unavailable"})
		return
	}

	provider := normalizeOAuthQuotaProvider(c.Query("provider"))
	account := strings.TrimSpace(c.Query("account"))
	if provider == "" || account == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "provider and account are required"})
		return
	}

	matches := make([]*coreauth.Auth, 0, 1)
	for _, auth := range h.authManager.List() {
		if auth == nil {
			continue
		}
		authProvider := strings.ToLower(strings.TrimSpace(auth.Provider))
		if authProvider != provider {
			if provider != "github-copilot" || !strings.HasPrefix(authProvider, "github") {
				continue
			}
		}

		accountType, accountValue := auth.AccountInfo()
		if accountType != "oauth" || accountValue == "" {
			continue
		}
		if oauthAccountMatches(accountValue, account) {
			matches = append(matches, auth)
		}
	}

	if len(matches) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "oauth account not found"})
		return
	}
	if len(matches) > 1 {
		authIndexes := make([]string, 0, len(matches))
		for _, auth := range matches {
			if auth == nil {
				continue
			}
			auth.EnsureIndex()
			if auth.Index != "" {
				authIndexes = append(authIndexes, auth.Index)
			}
		}
		c.JSON(http.StatusConflict, gin.H{
			"error":        "multiple oauth accounts matched",
			"auth_indexes": authIndexes,
		})
		return
	}

	auth := matches[0]
	auth.EnsureIndex()
	_, accountValue := auth.AccountInfo()

	modelQuotas := map[string]coreauth.QuotaState{}
	for model, state := range auth.ModelStates {
		if state == nil {
			continue
		}
		modelQuotas[model] = state.Quota
	}

	c.JSON(http.StatusOK, gin.H{
		"provider":     auth.Provider,
		"account":      accountValue,
		"auth_id":      auth.ID,
		"auth_index":   auth.Index,
		"quota":        auth.Quota,
		"model_quotas": modelQuotas,
	})
}