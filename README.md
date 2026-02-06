# CLIProxyAPI Plus

English | [Chinese](README_CN.md)

This is the Plus version of [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI), adding support for third-party providers on top of the mainline project.

All third-party provider support is maintained by community contributors; CLIProxyAPI does not provide technical support. Please contact the corresponding community maintainer if you need assistance.

The Plus release stays in lockstep with the mainline features.

## Differences from the Mainline

- Added GitHub Copilot support (OAuth login), provided by [em4go](https://github.com/em4go/CLIProxyAPI/tree/feature/github-copilot-auth)
- Added Kiro (AWS CodeWhisperer) support (OAuth login), provided by [fuko2935](https://github.com/fuko2935/CLIProxyAPI/tree/feature/kiro-integration), [Ravens2121](https://github.com/Ravens2121/CLIProxyAPIPlus/)

## New Features (Plus Enhanced)

- **OAuth Web Authentication**: Browser-based OAuth login for Kiro with beautiful web UI
- **Rate Limiter**: Built-in request rate limiting to prevent API abuse
- **Background Token Refresh**: Automatic token refresh 10 minutes before expiration
- **Metrics & Monitoring**: Request metrics collection for monitoring and debugging
- **Device Fingerprint**: Device fingerprint generation for enhanced security
- **Cooldown Management**: Smart cooldown mechanism for API rate limits
- **Usage Checker**: Real-time usage monitoring and quota management
- **Model Converter**: Unified model name conversion across providers
- **UTF-8 Stream Processing**: Improved streaming response handling

## Kiro Authentication

### Web-based OAuth Login

Access the Kiro OAuth web interface at:

```
http://your-server:8080/v0/oauth/kiro
```

This provides a browser-based OAuth flow for Kiro (AWS CodeWhisperer) authentication with:
- AWS Builder ID login
- AWS Identity Center (IDC) login
- Token import from Kiro IDE

## Management API: OAuth Quota

The management API exposes OAuth quota data for a specific provider + account.

Endpoints:
- `GET /v0/management/oauth-quota?provider=<provider>&account=<oauth_account>`
  - Returns the runtime quota snapshot (generic format).
- `GET /v0/management/oauth-quota/ui?provider=<provider>&account=<oauth_account>`
  - Returns UI-friendly quota data for `antigravity`, `codex`, `gemini-cli`, and `github-copilot`.
  - Falls back to provider-scoped format for other providers/models, returning `quota` and `model_quotas`.
  - Optional `project_id` is supported for `antigravity` and required for `gemini-cli` when not present in auth metadata.

Query parameters:
- `provider` (required): OAuth provider key (e.g. `antigravity`, `codex`, `gemini-cli`, `github-copilot`, `qwen`).
- `account` (required): OAuth account identifier (email/username).
- `project_id` (optional): Project ID override for `antigravity` and `gemini-cli`.

Response fields (common):
- `provider`, `account`, `auth_id`, `auth_index`, `format`, `data`.

UI-friendly payloads:
- `format=antigravity`: `{ projectId, groups[] }`
- `format=codex`: `{ planType, windows[] }`
- `format=gemini-cli`: `{ projectId, buckets[] }`
- `format=github-copilot`: Copilot usage payload with `quota_snapshots`.
- Other providers: `{ quota, model_quotas }` with `format=<provider>`.

Example:

```bash
curl -sS -H "Authorization: Bearer <MANAGEMENT_KEY>" \
  "http://127.0.0.1:8317/v0/management/oauth-quota/ui?provider=codex&account=user@example.com"
```

Example JSON (codex):

```json
{
  "provider": "codex",
  "account": "user@example.com",
  "auth_id": "codex-user@example.com-plus.json",
  "auth_index": "e43c0985bcd296bd",
  "format": "codex",
  "data": {
    "planType": "plus",
    "windows": [
      {
        "id": "five-hour",
        "label": "Primary Window",
        "labelKey": "codex_quota.primary_window",
        "usedPercent": 0,
        "resetLabel": "02-06 22:13"
      },
      {
        "id": "weekly",
        "label": "Secondary Window",
        "labelKey": "codex_quota.secondary_window",
        "usedPercent": 1,
        "resetLabel": "02-11 10:30"
      },
      {
        "id": "code-review-weekly",
        "label": "Code Review Secondary Window",
        "labelKey": "codex_quota.code_review_secondary_window",
        "usedPercent": 0,
        "resetLabel": "02-13 17:13"
      }
    ]
  }
}
```

Example JSON (antigravity):

```json
{
  "provider": "antigravity",
  "account": "user@example.com",
  "auth_id": "antigravity-user@example.com.json",
  "auth_index": "44f3f09d3439b6dd",
  "format": "antigravity",
  "data": {
    "projectId": "example-project-id",
    "groups": [
      {
        "id": "claude-gpt",
        "label": "Claude/GPT",
        "models": [
          "claude-sonnet-4-5-thinking",
          "claude-opus-4-5-thinking",
          "claude-sonnet-4-5",
          "gpt-oss-120b-medium"
        ],
        "remainingFraction": 1,
        "resetTime": "2026-02-13T14:12:14Z"
      },
      {
        "id": "gemini-3-pro",
        "label": "Gemini 3 Pro",
        "models": [
          "gemini-3-pro-high",
          "gemini-3-pro-low"
        ],
        "remainingFraction": 1,
        "resetTime": "2026-02-13T14:12:14Z"
      }
    ]
  }
}
```

Example JSON (github-copilot):

```json
{
  "provider": "github-copilot",
  "account": "user",
  "auth_id": "github-copilot-user.json",
  "auth_index": "8fa794212445bb46",
  "format": "github-copilot",
  "data": {
    "access_type_sku": "free_engaged_oss_quota",
    "copilot_plan": "individual",
    "quota_reset_date": "2026-03-01",
    "quota_snapshots": {
      "chat": {
        "entitlement": 0,
        "quota_remaining": 0,
        "remaining": 0,
        "percent_remaining": 100,
        "quota_id": "chat",
        "unlimited": true
      },
      "completions": {
        "entitlement": 0,
        "quota_remaining": 0,
        "remaining": 0,
        "percent_remaining": 100,
        "quota_id": "completions",
        "unlimited": true
      },
      "premium_interactions": {
        "entitlement": 300,
        "quota_remaining": 0,
        "remaining": 0,
        "percent_remaining": 80.03333333333333,
        "quota_id": "premium_interactions",
        "unlimited": false
      }
    }
  }
}
```

Example (fallback provider):

```bash
curl -sS -H "Authorization: Bearer <MANAGEMENT_KEY>" \
  "http://127.0.0.1:8317/v0/management/oauth-quota/ui?provider=qwen&account=user@example.com"
```

## Quick Deployment with Docker

### One-Command Deployment

```bash
# Create deployment directory
mkdir -p ~/cli-proxy && cd ~/cli-proxy

# Create docker-compose.yml
cat > docker-compose.yml << 'EOF'
services:
  cli-proxy-api:
    image: eceasy/cli-proxy-api-plus:latest
    container_name: cli-proxy-api-plus
    ports:
      - "8317:8317"
    volumes:
      - ./config.yaml:/CLIProxyAPI/config.yaml
      - ./auths:/root/.cli-proxy-api
      - ./logs:/CLIProxyAPI/logs
    restart: unless-stopped
EOF

# Download example config
curl -o config.yaml https://raw.githubusercontent.com/router-for-me/CLIProxyAPIPlus/main/config.example.yaml

# Pull and start
docker compose pull && docker compose up -d
```

### Configuration

Edit `config.yaml` before starting:

```yaml
# Basic configuration example
server:
  port: 8317

# Add your provider configurations here
```

### Update to Latest Version

```bash
cd ~/cli-proxy
docker compose pull && docker compose up -d
```

## Contributing

This project only accepts pull requests that relate to third-party provider support. Any pull requests unrelated to third-party provider support will be rejected.

If you need to submit any non-third-party provider changes, please open them against the [mainline](https://github.com/router-for-me/CLIProxyAPI) repository.

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.
