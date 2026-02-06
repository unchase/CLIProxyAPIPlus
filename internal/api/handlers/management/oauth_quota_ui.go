package management

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v6/internal/auth/codex"
	"github.com/router-for-me/CLIProxyAPI/v6/internal/runtime/geminicli"
	coreauth "github.com/router-for-me/CLIProxyAPI/v6/sdk/cliproxy/auth"
)

const (
	defaultAntigravityProjectID = "bamboo-precept-lgxtn"

	antigravityRequestUserAgent = "antigravity/1.11.5 windows/amd64"
	codexRequestUserAgent       = "codex_cli_rs/0.76.0 (Debian 13.0.0; x86_64) WindowsTerminal"
)

var antigravityQuotaURLs = []string{
	"https://daily-cloudcode-pa.googleapis.com/v1internal:fetchAvailableModels",
	"https://daily-cloudcode-pa.sandbox.googleapis.com/v1internal:fetchAvailableModels",
	"https://cloudcode-pa.googleapis.com/v1internal:fetchAvailableModels",
}

var (
	codexUsageURL     = "https://chatgpt.com/backend-api/wham/usage"
	geminiCliQuotaURL = "https://cloudcode-pa.googleapis.com/v1internal:retrieveUserQuota"
	copilotQuotaURL   = "https://api.github.com/copilot_internal/user"
)

// SetCopilotQuotaURLForTest overrides the Copilot quota URL and returns a restore function.
func SetCopilotQuotaURLForTest(url string) func() {
	prev := copilotQuotaURL
	if trimmed := strings.TrimSpace(url); trimmed != "" {
		copilotQuotaURL = trimmed
	}
	return func() { copilotQuotaURL = prev }
}

var geminiCliIgnoredPrefixes = []string{
	"gemini-2.0-flash",
}

var geminiCliQuotaGroups = []geminiCliQuotaGroupDefinition{
	{
		ID:               "gemini-flash-series",
		Label:            "Gemini Flash Series",
		PreferredModelID: "gemini-3-flash-preview",
		ModelIDs:         []string{"gemini-3-flash-preview", "gemini-2.5-flash", "gemini-2.5-flash-lite"},
	},
	{
		ID:               "gemini-pro-series",
		Label:            "Gemini Pro Series",
		PreferredModelID: "gemini-3-pro-preview",
		ModelIDs:         []string{"gemini-3-pro-preview", "gemini-2.5-pro"},
	},
}

var antigravityQuotaGroups = []antigravityQuotaGroupDefinition{
	{
		ID:          "claude-gpt",
		Label:       "Claude/GPT",
		Identifiers: []string{"claude-sonnet-4-5-thinking", "claude-opus-4-5-thinking", "claude-sonnet-4-5", "gpt-oss-120b-medium"},
	},
	{
		ID:          "gemini-3-pro",
		Label:       "Gemini 3 Pro",
		Identifiers: []string{"gemini-3-pro-high", "gemini-3-pro-low"},
	},
	{
		ID:          "gemini-2-5-flash",
		Label:       "Gemini 2.5 Flash",
		Identifiers: []string{"gemini-2.5-flash", "gemini-2.5-flash-thinking"},
	},
	{
		ID:          "gemini-2-5-flash-lite",
		Label:       "Gemini 2.5 Flash Lite",
		Identifiers: []string{"gemini-2.5-flash-lite"},
	},
	{
		ID:          "gemini-2-5-cu",
		Label:       "Gemini 2.5 CU",
		Identifiers: []string{"rev19-uic3-1p"},
	},
	{
		ID:          "gemini-3-flash",
		Label:       "Gemini 3 Flash",
		Identifiers: []string{"gemini-3-flash"},
	},
	{
		ID:             "gemini-image",
		Label:          "gemini-3-pro-image",
		Identifiers:    []string{"gemini-3-pro-image"},
		LabelFromModel: true,
	},
}

type oauthQuotaUIResponse struct {
	Provider  string `json:"provider"`
	Account   string `json:"account"`
	AuthID    string `json:"auth_id"`
	AuthIndex string `json:"auth_index"`
	Format    string `json:"format"`
	Data      any    `json:"data,omitempty"`
}

type antigravityQuotaInfo struct {
	DisplayName string `json:"displayName"`
	QuotaInfo   struct {
		RemainingFraction any    `json:"remainingFraction"`
		Remaining         any    `json:"remaining"`
		ResetTime         string `json:"resetTime"`
	} `json:"quotaInfo"`
	QuotaInfoAlt struct {
		RemainingFraction any    `json:"remainingFraction"`
		Remaining         any    `json:"remaining"`
		ResetTime         string `json:"resetTime"`
	} `json:"quota_info"`
}

type antigravityQuotaGroupDefinition struct {
	ID             string
	Label          string
	Identifiers    []string
	LabelFromModel bool
}

type antigravityQuotaGroup struct {
	ID                string   `json:"id"`
	Label             string   `json:"label"`
	Models            []string `json:"models"`
	RemainingFraction float64  `json:"remainingFraction"`
	ResetTime         string   `json:"resetTime,omitempty"`
}

type codexUsagePayload struct {
	PlanType          string              `json:"plan_type"`
	PlanTypeAlt       string              `json:"planType"`
	RateLimit         *codexRateLimitInfo `json:"rate_limit"`
	RateLimitAlt      *codexRateLimitInfo `json:"rateLimit"`
	CodeReviewRate    *codexRateLimitInfo `json:"code_review_rate_limit"`
	CodeReviewRateAlt *codexRateLimitInfo `json:"codeReviewRateLimit"`
}

type codexRateLimitInfo struct {
	Allowed            *bool             `json:"allowed"`
	LimitReached       *bool             `json:"limit_reached"`
	LimitReachedAlt    *bool             `json:"limitReached"`
	PrimaryWindow      *codexUsageWindow `json:"primary_window"`
	PrimaryWindowAlt   *codexUsageWindow `json:"primaryWindow"`
	SecondaryWindow    *codexUsageWindow `json:"secondary_window"`
	SecondaryWindowAlt *codexUsageWindow `json:"secondaryWindow"`
}

type codexUsageWindow struct {
	UsedPercent           any `json:"used_percent"`
	UsedPercentAlt        any `json:"usedPercent"`
	LimitWindowSeconds    any `json:"limit_window_seconds"`
	LimitWindowSecondsAlt any `json:"limitWindowSeconds"`
	ResetAfterSeconds     any `json:"reset_after_seconds"`
	ResetAfterSecondsAlt  any `json:"resetAfterSeconds"`
	ResetAt               any `json:"reset_at"`
	ResetAtAlt            any `json:"resetAt"`
}

type codexQuotaWindow struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	LabelKey    string   `json:"labelKey,omitempty"`
	UsedPercent *float64 `json:"usedPercent"`
	ResetLabel  string   `json:"resetLabel"`
}

type codexQuotaUIData struct {
	PlanType string             `json:"planType,omitempty"`
	Windows  []codexQuotaWindow `json:"windows"`
}

type geminiCliQuotaPayload struct {
	Buckets []geminiCliQuotaBucket `json:"buckets"`
}

type geminiCliQuotaBucket struct {
	ModelID              string `json:"modelId"`
	ModelIDAlt           string `json:"model_id"`
	TokenType            string `json:"tokenType"`
	TokenTypeAlt         string `json:"token_type"`
	RemainingFraction    any    `json:"remainingFraction"`
	RemainingFractionAlt any    `json:"remaining_fraction"`
	RemainingAmount      any    `json:"remainingAmount"`
	RemainingAmountAlt   any    `json:"remaining_amount"`
	ResetTime            string `json:"resetTime"`
	ResetTimeAlt         string `json:"reset_time"`
}

type geminiCliParsedBucket struct {
	ModelID           string
	TokenType         string
	RemainingFraction *float64
	RemainingAmount   *float64
	ResetTime         string
}

type geminiCliQuotaGroupDefinition struct {
	ID               string
	Label            string
	PreferredModelID string
	ModelIDs         []string
}

type geminiCliQuotaBucketState struct {
	ID                string   `json:"id"`
	Label             string   `json:"label"`
	RemainingFraction *float64 `json:"remainingFraction"`
	RemainingAmount   *float64 `json:"remainingAmount"`
	ResetTime         string   `json:"resetTime,omitempty"`
	TokenType         string   `json:"tokenType"`
	ModelIDs          []string `json:"modelIds,omitempty"`
}

type geminiCliQuotaUIData struct {
	ProjectID string                      `json:"projectId"`
	Buckets   []geminiCliQuotaBucketState `json:"buckets"`
}

// GetOAuthQuotaUI returns UI-ready quota information for the given OAuth provider and account.
//
// Endpoint:
//
//	GET /v0/management/oauth-quota/ui?provider=<provider>&account=<oauth_account>
func (h *Handler) GetOAuthQuotaUI(c *gin.Context) {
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

	response := oauthQuotaUIResponse{
		Provider:  auth.Provider,
		Account:   accountValue,
		AuthID:    auth.ID,
		AuthIndex: auth.Index,
	}

	switch provider {
	case "antigravity":
		projectID := resolveProjectID(c, auth, defaultAntigravityProjectID)
		groups, status, err := h.fetchAntigravityQuotaGroups(c.Request.Context(), auth, projectID)
		if err != nil {
			c.JSON(status, gin.H{"error": err.Error()})
			return
		}
		response.Format = "antigravity"
		response.Data = gin.H{
			"projectId": projectID,
			"groups":    groups,
		}
	case "codex":
		data, status, err := h.fetchCodexQuotaUI(c.Request.Context(), auth)
		if err != nil {
			c.JSON(status, gin.H{"error": err.Error()})
			return
		}
		response.Format = "codex"
		response.Data = data
	case "gemini-cli":
		projectID := resolveProjectID(c, auth, "")
		if projectID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "project_id is required"})
			return
		}
		data, status, err := h.fetchGeminiCliQuotaUI(c.Request.Context(), auth, projectID)
		if err != nil {
			c.JSON(status, gin.H{"error": err.Error()})
			return
		}
		response.Format = "gemini-cli"
		response.Data = data
	case "github-copilot":
		data, status, err := h.fetchCopilotQuotaUI(c.Request.Context(), auth)
		if err != nil {
			c.JSON(status, gin.H{"error": err.Error()})
			return
		}
		response.Format = "github-copilot"
		response.Data = data
	default:
		modelQuotas := map[string]coreauth.QuotaState{}
		for model, state := range auth.ModelStates {
			if state == nil {
				continue
			}
			modelQuotas[model] = state.Quota
		}
		response.Format = provider
		response.Data = gin.H{
			"quota":        auth.Quota,
			"model_quotas": modelQuotas,
		}
	}

	c.JSON(http.StatusOK, response)
}

func resolveProjectID(c *gin.Context, auth *coreauth.Auth, fallback string) string {
	queryProjectID := strings.TrimSpace(c.Query("project_id"))
	if queryProjectID == "" {
		queryProjectID = strings.TrimSpace(c.Query("projectId"))
	}
	if queryProjectID != "" {
		return queryProjectID
	}

	if auth != nil {
		if auth.Attributes != nil {
			if v := strings.TrimSpace(auth.Attributes["project_id"]); v != "" {
				return v
			}
			if v := strings.TrimSpace(auth.Attributes["projectId"]); v != "" {
				return v
			}
		}
		if v := strings.TrimSpace(stringValue(auth.Metadata, "project_id")); v != "" {
			return v
		}
		if v := strings.TrimSpace(stringValue(auth.Metadata, "projectId")); v != "" {
			return v
		}
		if shared := geminicli.ResolveSharedCredential(auth.Runtime); shared != nil {
			metadata := shared.MetadataSnapshot()
			if v := strings.TrimSpace(stringValue(metadata, "project_id")); v != "" {
				return v
			}
			if v := strings.TrimSpace(stringValue(metadata, "projectId")); v != "" {
				return v
			}
		}
	}

	return fallback
}

func (h *Handler) fetchAntigravityQuotaGroups(ctx context.Context, auth *coreauth.Auth, projectID string) ([]antigravityQuotaGroup, int, error) {
	token, err := h.resolveTokenForAuth(ctx, auth)
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("failed to refresh antigravity token")
	}
	if token == "" {
		return nil, http.StatusBadRequest, errors.New("antigravity token not found")
	}

	requestBody, _ := json.Marshal(gin.H{"project": projectID})
	headers := map[string]string{
		"Authorization": "Bearer " + token,
		"Content-Type":  "application/json",
		"User-Agent":    antigravityRequestUserAgent,
	}

	var lastErr error
	var lastStatus int
	var priorityStatus int

	for _, url := range antigravityQuotaURLs {
		status, body, err := h.doQuotaRequest(ctx, auth, http.MethodPost, url, headers, requestBody)
		if err != nil {
			lastErr = err
			lastStatus = http.StatusBadGateway
			continue
		}
		if status < http.StatusOK || status >= http.StatusMultipleChoices {
			lastErr = errors.New("antigravity quota request failed")
			lastStatus = status
			if status == http.StatusForbidden || status == http.StatusNotFound {
				priorityStatus = status
			}
			continue
		}

		var payload map[string]any
		if errUnmarshal := json.Unmarshal(body, &payload); errUnmarshal != nil {
			lastErr = errors.New("failed to parse antigravity quota payload")
			lastStatus = http.StatusBadGateway
			continue
		}

		modelsRaw, ok := payload["models"].(map[string]any)
		if !ok || len(modelsRaw) == 0 {
			lastErr = errors.New("antigravity quota models missing")
			lastStatus = http.StatusBadGateway
			continue
		}

		models := make(map[string]antigravityQuotaInfo, len(modelsRaw))
		for key, value := range modelsRaw {
			if value == nil {
				continue
			}
			data, errMarshal := json.Marshal(value)
			if errMarshal != nil {
				continue
			}
			var info antigravityQuotaInfo
			if errUnmarshal := json.Unmarshal(data, &info); errUnmarshal != nil {
				continue
			}
			models[key] = info
		}

		groups := buildAntigravityQuotaGroups(models)
		if len(groups) == 0 {
			lastErr = errors.New("antigravity quota models missing")
			lastStatus = http.StatusBadGateway
			continue
		}

		return groups, http.StatusOK, nil
	}

	if priorityStatus != 0 {
		lastStatus = priorityStatus
	}
	if lastStatus == 0 {
		lastStatus = http.StatusBadGateway
	}
	if lastErr == nil {
		lastErr = errors.New("antigravity quota request failed")
	}
	return nil, lastStatus, lastErr
}

func (h *Handler) fetchCodexQuotaUI(ctx context.Context, auth *coreauth.Auth) (*codexQuotaUIData, int, error) {
	token, err := h.resolveTokenForAuth(ctx, auth)
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("failed to refresh codex token")
	}
	if token == "" {
		return nil, http.StatusBadRequest, errors.New("codex token not found")
	}

	accountID := resolveCodexAccountID(auth)
	if accountID == "" {
		return nil, http.StatusBadRequest, errors.New("codex account id missing")
	}

	headers := map[string]string{
		"Authorization":      "Bearer " + token,
		"Content-Type":       "application/json",
		"User-Agent":         codexRequestUserAgent,
		"Chatgpt-Account-Id": accountID,
	}

	status, body, err := h.doQuotaRequest(ctx, auth, http.MethodGet, codexUsageURL, headers, nil)
	if err != nil {
		return nil, http.StatusBadGateway, errors.New("codex quota request failed")
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return nil, status, errors.New("codex quota request failed")
	}

	var payload codexUsagePayload
	if errUnmarshal := json.Unmarshal(body, &payload); errUnmarshal != nil {
		return nil, http.StatusBadGateway, errors.New("failed to parse codex quota payload")
	}

	windows := buildCodexQuotaWindows(payload)
	planType := strings.TrimSpace(payload.PlanType)
	if planType == "" {
		planType = strings.TrimSpace(payload.PlanTypeAlt)
	}

	return &codexQuotaUIData{
		PlanType: planType,
		Windows:  windows,
	}, http.StatusOK, nil
}

func (h *Handler) fetchGeminiCliQuotaUI(ctx context.Context, auth *coreauth.Auth, projectID string) (*geminiCliQuotaUIData, int, error) {
	token, err := h.resolveTokenForAuth(ctx, auth)
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("failed to refresh gemini cli token")
	}
	if token == "" {
		return nil, http.StatusBadRequest, errors.New("gemini cli token not found")
	}

	requestBody, _ := json.Marshal(gin.H{"project": projectID})
	headers := map[string]string{
		"Authorization": "Bearer " + token,
		"Content-Type":  "application/json",
	}

	status, body, err := h.doQuotaRequest(ctx, auth, http.MethodPost, geminiCliQuotaURL, headers, requestBody)
	if err != nil {
		return nil, http.StatusBadGateway, errors.New("gemini cli quota request failed")
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return nil, status, errors.New("gemini cli quota request failed")
	}

	var payload geminiCliQuotaPayload
	if errUnmarshal := json.Unmarshal(body, &payload); errUnmarshal != nil {
		return nil, http.StatusBadGateway, errors.New("failed to parse gemini cli quota payload")
	}

	parsedBuckets := parseGeminiCliBuckets(payload.Buckets)
	buckets := buildGeminiCliQuotaBuckets(parsedBuckets)

	return &geminiCliQuotaUIData{
		ProjectID: projectID,
		Buckets:   buckets,
	}, http.StatusOK, nil
}

func (h *Handler) fetchCopilotQuotaUI(ctx context.Context, auth *coreauth.Auth) (*CopilotUsageResponse, int, error) {
	token, err := h.resolveTokenForAuth(ctx, auth)
	if err != nil {
		return nil, http.StatusBadRequest, errors.New("failed to refresh copilot token")
	}
	if token == "" {
		return nil, http.StatusBadRequest, errors.New("copilot token not found")
	}

	headers := map[string]string{
		"Authorization": "Bearer " + token,
		"User-Agent":    "CLIProxyAPIPlus",
		"Accept":        "application/json",
	}

	status, body, err := h.doQuotaRequest(ctx, auth, http.MethodGet, copilotQuotaURL, headers, nil)
	if err != nil {
		return nil, http.StatusBadGateway, errors.New("copilot quota request failed")
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return nil, status, errors.New("copilot quota request failed")
	}

	var usage CopilotUsageResponse
	if errUnmarshal := json.Unmarshal(body, &usage); errUnmarshal != nil {
		return nil, http.StatusBadGateway, errors.New("failed to parse copilot quota payload")
	}

	return &usage, http.StatusOK, nil
}

func (h *Handler) doQuotaRequest(ctx context.Context, auth *coreauth.Auth, method, url string, headers map[string]string, body []byte) (int, []byte, error) {
	var reader *bytes.Reader
	if len(body) > 0 {
		reader = bytes.NewReader(body)
	} else {
		reader = bytes.NewReader(nil)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return 0, nil, err
	}

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	httpClient := &http.Client{
		Timeout:   defaultAPICallTimeout,
		Transport: h.apiCallTransport(auth),
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}

	return resp.StatusCode, data, nil
}

func resolveCodexAccountID(auth *coreauth.Auth) string {
	if auth == nil {
		return ""
	}
	if v := strings.TrimSpace(stringValue(auth.Metadata, "account_id")); v != "" {
		return v
	}
	if v := strings.TrimSpace(stringValue(auth.Metadata, "accountId")); v != "" {
		return v
	}
	idToken := strings.TrimSpace(stringValue(auth.Metadata, "id_token"))
	if idToken == "" {
		return ""
	}
	claims, err := codex.ParseJWTToken(idToken)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(claims.GetAccountID())
}

func buildAntigravityQuotaGroups(models map[string]antigravityQuotaInfo) []antigravityQuotaGroup {
	groups := make([]antigravityQuotaGroup, 0, len(antigravityQuotaGroups))
	var geminiProReset string

	buildGroup := func(def antigravityQuotaGroupDefinition, overrideReset string) *antigravityQuotaGroup {
		matches := make([]string, 0, len(def.Identifiers))
		entries := make([]antigravityQuotaInfo, 0, len(def.Identifiers))
		for _, identifier := range def.Identifiers {
			if id, entry, ok := findAntigravityModel(models, identifier); ok {
				matches = append(matches, id)
				entries = append(entries, entry)
			}
		}

		if len(entries) == 0 {
			return nil
		}

		var remainingValues []float64
		resetTime := ""
		displayName := ""

		for _, entry := range entries {
			info := getAntigravityQuotaInfo(entry)
			if info.RemainingFraction == nil {
				if info.ResetTime != "" {
					zero := 0.0
					info.RemainingFraction = &zero
				} else {
					continue
				}
			}
			remainingValues = append(remainingValues, *info.RemainingFraction)
			if resetTime == "" {
				resetTime = info.ResetTime
			}
			if displayName == "" {
				displayName = info.DisplayName
			}
		}

		if len(remainingValues) == 0 {
			return nil
		}

		remaining := remainingValues[0]
		for _, value := range remainingValues[1:] {
			if value < remaining {
				remaining = value
			}
		}

		label := def.Label
		if def.LabelFromModel && displayName != "" {
			label = displayName
		}
		if overrideReset != "" {
			resetTime = overrideReset
		}

		return &antigravityQuotaGroup{
			ID:                def.ID,
			Label:             label,
			Models:            matches,
			RemainingFraction: remaining,
			ResetTime:         resetTime,
		}
	}

	if len(antigravityQuotaGroups) < 7 {
		return nil
	}

	claudeGroup := buildGroup(antigravityQuotaGroups[0], "")
	if claudeGroup != nil {
		groups = append(groups, *claudeGroup)
	}

	geminiProGroup := buildGroup(antigravityQuotaGroups[1], "")
	if geminiProGroup != nil {
		geminiProReset = geminiProGroup.ResetTime
		groups = append(groups, *geminiProGroup)
	}

	for i := 2; i < len(antigravityQuotaGroups)-1; i++ {
		group := buildGroup(antigravityQuotaGroups[i], "")
		if group != nil {
			groups = append(groups, *group)
		}
	}

	imageGroup := buildGroup(antigravityQuotaGroups[len(antigravityQuotaGroups)-1], geminiProReset)
	if imageGroup != nil {
		groups = append(groups, *imageGroup)
	}

	return groups
}

type antigravityQuotaInfoState struct {
	RemainingFraction *float64
	ResetTime         string
	DisplayName       string
}

func getAntigravityQuotaInfo(entry antigravityQuotaInfo) antigravityQuotaInfoState {
	info := entry.QuotaInfo
	if entry.QuotaInfoAlt.RemainingFraction != nil || entry.QuotaInfoAlt.Remaining != nil || entry.QuotaInfoAlt.ResetTime != "" {
		info = entry.QuotaInfoAlt
	}

	remainingRaw := info.RemainingFraction
	if remainingRaw == nil {
		remainingRaw = info.Remaining
	}
	remaining := normalizeQuotaFraction(remainingRaw)

	reset := strings.TrimSpace(info.ResetTime)
	display := strings.TrimSpace(entry.DisplayName)

	return antigravityQuotaInfoState{
		RemainingFraction: remaining,
		ResetTime:         reset,
		DisplayName:       display,
	}
}

func findAntigravityModel(models map[string]antigravityQuotaInfo, identifier string) (string, antigravityQuotaInfo, bool) {
	if entry, ok := models[identifier]; ok {
		return identifier, entry, true
	}

	for key, entry := range models {
		if strings.EqualFold(strings.TrimSpace(entry.DisplayName), identifier) {
			if key == "" {
				return "", antigravityQuotaInfo{}, false
			}
			return key, entry, true
		}
	}
	return "", antigravityQuotaInfo{}, false
}

func buildCodexQuotaWindows(payload codexUsagePayload) []codexQuotaWindow {
	const fiveHourSeconds = 18000
	const weekSeconds = 604800

	windowMeta := []struct {
		ID       string
		Label    string
		LabelKey string
	}{
		{ID: "five-hour", Label: "Primary Window", LabelKey: "codex_quota.primary_window"},
		{ID: "weekly", Label: "Secondary Window", LabelKey: "codex_quota.secondary_window"},
		{ID: "code-review-five-hour", Label: "Code Review Primary Window", LabelKey: "codex_quota.code_review_primary_window"},
		{ID: "code-review-weekly", Label: "Code Review Secondary Window", LabelKey: "codex_quota.code_review_secondary_window"},
	}

	rateLimit := payload.RateLimit
	if rateLimit == nil {
		rateLimit = payload.RateLimitAlt
	}
	reviewLimit := payload.CodeReviewRate
	if reviewLimit == nil {
		reviewLimit = payload.CodeReviewRateAlt
	}

	windows := make([]codexQuotaWindow, 0, 4)

	addWindow := func(metaIndex int, window *codexUsageWindow, limitReached *bool, allowed *bool) {
		if window == nil {
			return
		}
		resetLabel := formatCodexResetLabel(window)
		usedPercentRaw := normalizeNumberValue(window.UsedPercent)
		if usedPercentRaw == nil {
			usedPercentRaw = normalizeNumberValue(window.UsedPercentAlt)
		}
		isLimitReached := false
		if limitReached != nil && *limitReached {
			isLimitReached = true
		}
		if allowed != nil && !*allowed {
			isLimitReached = true
		}

		var usedPercent *float64
		if usedPercentRaw != nil {
			usedPercent = usedPercentRaw
		} else if isLimitReached && resetLabel != "-" {
			full := 100.0
			usedPercent = &full
		}

		meta := windowMeta[metaIndex]
		windows = append(windows, codexQuotaWindow{
			ID:          meta.ID,
			Label:       meta.Label,
			LabelKey:    meta.LabelKey,
			UsedPercent: usedPercent,
			ResetLabel:  resetLabel,
		})
	}

	pickWindows := func(limitInfo *codexRateLimitInfo) (fiveHour *codexUsageWindow, weekly *codexUsageWindow) {
		if limitInfo == nil {
			return nil, nil
		}
		candidates := []*codexUsageWindow{limitInfo.PrimaryWindow, limitInfo.PrimaryWindowAlt, limitInfo.SecondaryWindow, limitInfo.SecondaryWindowAlt}
		for _, window := range candidates {
			if window == nil {
				continue
			}
			seconds := normalizeNumberValue(window.LimitWindowSeconds)
			if seconds == nil {
				seconds = normalizeNumberValue(window.LimitWindowSecondsAlt)
			}
			if seconds == nil {
				continue
			}
			if int(*seconds) == fiveHourSeconds && fiveHour == nil {
				fiveHour = window
			} else if int(*seconds) == weekSeconds && weekly == nil {
				weekly = window
			}
		}
		return fiveHour, weekly
	}

	rateFive, rateWeek := pickWindows(rateLimit)
	addWindow(0, rateFive, boolPointer(rateLimit, "limit_reached"), resolveAllowed(rateLimit))
	addWindow(1, rateWeek, boolPointer(rateLimit, "limit_reached"), resolveAllowed(rateLimit))

	reviewFive, reviewWeek := pickWindows(reviewLimit)
	addWindow(2, reviewFive, boolPointer(reviewLimit, "limit_reached"), resolveAllowed(reviewLimit))
	addWindow(3, reviewWeek, boolPointer(reviewLimit, "limit_reached"), resolveAllowed(reviewLimit))

	return windows
}

func boolPointer(info *codexRateLimitInfo, field string) *bool {
	if info == nil {
		return nil
	}
	switch field {
	case "limit_reached":
		if info.LimitReached != nil {
			return info.LimitReached
		}
		return info.LimitReachedAlt
	default:
		return nil
	}
}

func resolveAllowed(info *codexRateLimitInfo) *bool {
	if info == nil {
		return nil
	}
	return info.Allowed
}

func formatCodexResetLabel(window *codexUsageWindow) string {
	if window == nil {
		return "-"
	}
	resetAt := normalizeNumberValue(window.ResetAt)
	if resetAt == nil {
		resetAt = normalizeNumberValue(window.ResetAtAlt)
	}
	if resetAt != nil && *resetAt > 0 {
		return formatUnixSeconds(*resetAt)
	}
	resetAfter := normalizeNumberValue(window.ResetAfterSeconds)
	if resetAfter == nil {
		resetAfter = normalizeNumberValue(window.ResetAfterSecondsAlt)
	}
	if resetAfter != nil && *resetAfter > 0 {
		target := time.Now().Add(time.Duration(*resetAfter) * time.Second)
		return formatUnixSeconds(float64(target.Unix()))
	}
	return "-"
}

func formatUnixSeconds(value float64) string {
	if value <= 0 {
		return "-"
	}
	ts := time.Unix(int64(value), 0)
	return ts.Format("01-02 15:04")
}

func parseGeminiCliBuckets(buckets []geminiCliQuotaBucket) []geminiCliParsedBucket {
	parsed := make([]geminiCliParsedBucket, 0, len(buckets))
	for _, bucket := range buckets {
		modelID := strings.TrimSpace(bucket.ModelID)
		if modelID == "" {
			modelID = strings.TrimSpace(bucket.ModelIDAlt)
		}
		if modelID == "" {
			continue
		}
		tokenType := strings.TrimSpace(bucket.TokenType)
		if tokenType == "" {
			tokenType = strings.TrimSpace(bucket.TokenTypeAlt)
		}

		remainingFraction := normalizeQuotaFraction(bucket.RemainingFraction)
		if remainingFraction == nil {
			remainingFraction = normalizeQuotaFraction(bucket.RemainingFractionAlt)
		}
		remainingAmount := normalizeNumberValue(bucket.RemainingAmount)
		if remainingAmount == nil {
			remainingAmount = normalizeNumberValue(bucket.RemainingAmountAlt)
		}

		resetTime := strings.TrimSpace(bucket.ResetTime)
		if resetTime == "" {
			resetTime = strings.TrimSpace(bucket.ResetTimeAlt)
		}

		if remainingFraction == nil {
			if remainingAmount != nil {
				if *remainingAmount <= 0 {
					zero := 0.0
					remainingFraction = &zero
				}
			} else if resetTime != "" {
				zero := 0.0
				remainingFraction = &zero
			}
		}

		parsed = append(parsed, geminiCliParsedBucket{
			ModelID:           modelID,
			TokenType:         tokenType,
			RemainingFraction: remainingFraction,
			RemainingAmount:   remainingAmount,
			ResetTime:         resetTime,
		})
	}
	return parsed
}

func buildGeminiCliQuotaBuckets(buckets []geminiCliParsedBucket) []geminiCliQuotaBucketState {
	if len(buckets) == 0 {
		return nil
	}

	type bucketGroup struct {
		ID                string
		Label             string
		TokenType         string
		ModelIDs          []string
		PreferredModelID  string
		PreferredBucket   *geminiCliParsedBucket
		FallbackRemaining *float64
		FallbackAmount    *float64
		FallbackResetTime string
	}

	groupLookup := map[string]geminiCliQuotaGroupDefinition{}
	for _, group := range geminiCliQuotaGroups {
		for _, modelID := range group.ModelIDs {
			groupLookup[modelID] = group
		}
	}

	grouped := map[string]*bucketGroup{}

	for _, bucket := range buckets {
		if isIgnoredGeminiCliModel(bucket.ModelID) {
			continue
		}
		groupDef, ok := groupLookup[bucket.ModelID]
		groupID := bucket.ModelID
		label := bucket.ModelID
		preferred := ""
		if ok {
			groupID = groupDef.ID
			label = groupDef.Label
			preferred = groupDef.PreferredModelID
		}

		key := groupID + "::" + strings.ToLower(bucket.TokenType)
		group := grouped[key]
		if group == nil {
			group = &bucketGroup{
				ID:               groupID,
				Label:            label,
				TokenType:        bucket.TokenType,
				PreferredModelID: preferred,
			}
			grouped[key] = group
		}

		group.ModelIDs = append(group.ModelIDs, bucket.ModelID)
		group.FallbackRemaining = minNullableNumber(group.FallbackRemaining, bucket.RemainingFraction)
		group.FallbackAmount = minNullableNumber(group.FallbackAmount, bucket.RemainingAmount)
		group.FallbackResetTime = pickEarlierResetTime(group.FallbackResetTime, bucket.ResetTime)

		if group.PreferredModelID != "" && bucket.ModelID == group.PreferredModelID {
			group.PreferredBucket = &bucket
		}
	}

	output := make([]geminiCliQuotaBucketState, 0, len(grouped))
	for _, group := range grouped {
		remainingFraction := group.FallbackRemaining
		remainingAmount := group.FallbackAmount
		resetTime := group.FallbackResetTime
		if group.PreferredBucket != nil {
			remainingFraction = group.PreferredBucket.RemainingFraction
			remainingAmount = group.PreferredBucket.RemainingAmount
			resetTime = group.PreferredBucket.ResetTime
		}

		modelIDs := uniqueStrings(group.ModelIDs)

		output = append(output, geminiCliQuotaBucketState{
			ID:                group.ID,
			Label:             group.Label,
			RemainingFraction: remainingFraction,
			RemainingAmount:   remainingAmount,
			ResetTime:         resetTime,
			TokenType:         group.TokenType,
			ModelIDs:          modelIDs,
		})
	}

	sort.Slice(output, func(i, j int) bool {
		return output[i].Label < output[j].Label
	})

	return output
}

func isIgnoredGeminiCliModel(modelID string) bool {
	for _, prefix := range geminiCliIgnoredPrefixes {
		if strings.HasPrefix(modelID, prefix) {
			return true
		}
	}
	return false
}

func pickEarlierResetTime(current, next string) string {
	if current == "" {
		return next
	}
	if next == "" {
		return current
	}
	currentTime, errCurrent := time.Parse(time.RFC3339, current)
	nextTime, errNext := time.Parse(time.RFC3339, next)
	if errCurrent != nil || errNext != nil {
		return current
	}
	if nextTime.Before(currentTime) {
		return next
	}
	return current
}

func minNullableNumber(current, next *float64) *float64 {
	if current == nil {
		return next
	}
	if next == nil {
		return current
	}
	if *next < *current {
		return next
	}
	return current
}

func normalizeNumberValue(value any) *float64 {
	switch typed := value.(type) {
	case float64:
		return &typed
	case float32:
		v := float64(typed)
		return &v
	case int:
		v := float64(typed)
		return &v
	case int64:
		v := float64(typed)
		return &v
	case int32:
		v := float64(typed)
		return &v
	case uint:
		v := float64(typed)
		return &v
	case uint64:
		v := float64(typed)
		return &v
	case json.Number:
		if f, err := typed.Float64(); err == nil {
			return &f
		}
	case string:
		if trimmed := strings.TrimSpace(typed); trimmed != "" {
			if f, err := json.Number(trimmed).Float64(); err == nil {
				return &f
			}
		}
	}
	return nil
}

func normalizeQuotaFraction(value any) *float64 {
	raw := normalizeNumberValue(value)
	if raw == nil {
		return nil
	}
	out := *raw
	if out > 1 {
		out = out / 100
	}
	if out < 0 {
		out = 0
	}
	if out > 1 {
		out = 1
	}
	return &out
}

func uniqueStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
