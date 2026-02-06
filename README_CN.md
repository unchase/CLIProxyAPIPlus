# CLIProxyAPI Plus

[English](README.md) | 中文

这是 [CLIProxyAPI](https://github.com/router-for-me/CLIProxyAPI) 的 Plus 版本，在原有基础上增加了第三方供应商的支持。

所有的第三方供应商支持都由第三方社区维护者提供，CLIProxyAPI 不提供技术支持。如需取得支持，请与对应的社区维护者联系。

该 Plus 版本的主线功能与主线功能强制同步。

## 与主线版本版本差异

- 新增 GitHub Copilot 支持（OAuth 登录），由[em4go](https://github.com/em4go/CLIProxyAPI/tree/feature/github-copilot-auth)提供
- 新增 Kiro (AWS CodeWhisperer) 支持 (OAuth 登录), 由[fuko2935](https://github.com/fuko2935/CLIProxyAPI/tree/feature/kiro-integration)、[Ravens2121](https://github.com/Ravens2121/CLIProxyAPIPlus/)提供

## 新增功能 (Plus 增强版)

- **OAuth Web 认证**: 基于浏览器的 Kiro OAuth 登录，提供美观的 Web UI
- **请求限流器**: 内置请求限流，防止 API 滥用
- **后台令牌刷新**: 过期前 10 分钟自动刷新令牌
- **监控指标**: 请求指标收集，用于监控和调试
- **设备指纹**: 设备指纹生成，增强安全性
- **冷却管理**: 智能冷却机制，应对 API 速率限制
- **用量检查器**: 实时用量监控和配额管理
- **模型转换器**: 跨供应商的统一模型名称转换
- **UTF-8 流处理**: 改进的流式响应处理

## Kiro 认证

### 网页端 OAuth 登录

访问 Kiro OAuth 网页认证界面：

```
http://your-server:8080/v0/oauth/kiro
```

提供基于浏览器的 Kiro (AWS CodeWhisperer) OAuth 认证流程，支持：
- AWS Builder ID 登录
- AWS Identity Center (IDC) 登录
- 从 Kiro IDE 导入令牌

## 管理 API：OAuth 配额

管理 API 支持按 provider + account 查询 OAuth 配额。

接口：
- `GET /v0/management/oauth-quota?provider=<provider>&account=<oauth_account>`
  - 返回运行时配额快照（通用格式）。
- `GET /v0/management/oauth-quota/ui?provider=<provider>&account=<oauth_account>`
  - 返回 UI 友好的配额数据，支持 `antigravity`、`codex`、`gemini-cli`、`github-copilot`。
  - 其它 provider/模型会回退到对应 provider 格式，返回 `quota` 和 `model_quotas`。
  - `antigravity` 可选 `project_id`，`gemini-cli` 在元数据缺失时需要 `project_id`。

参数：
- `provider`（必填）：OAuth provider 标识（如 `antigravity`、`codex`、`gemini-cli`、`github-copilot`、`qwen`）。
- `account`（必填）：OAuth 账号标识（邮箱或用户名）。
- `project_id`（可选）：`antigravity`/`gemini-cli` 的项目 ID 覆盖。

通用响应字段：
- `provider`、`account`、`auth_id`、`auth_index`、`format`、`data`。

UI 友好格式：
- `format=antigravity`：`{ projectId, groups[] }`
- `format=codex`：`{ planType, windows[] }`
- `format=gemini-cli`：`{ projectId, buckets[] }`
- `format=github-copilot`：Copilot 使用信息，包含 `quota_snapshots`。
- 其它 provider：`{ quota, model_quotas }`，且 `format=<provider>`。

示例：

```bash
curl -sS -H "Authorization: Bearer <MANAGEMENT_KEY>" \
  "http://127.0.0.1:8317/v0/management/oauth-quota/ui?provider=codex&account=user@example.com"
```

示例 JSON（codex）：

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

示例 JSON（antigravity）：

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

示例 JSON（github-copilot）：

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

示例（其它 provider）：

```bash
curl -sS -H "Authorization: Bearer <MANAGEMENT_KEY>" \
  "http://127.0.0.1:8317/v0/management/oauth-quota/ui?provider=qwen&account=user@example.com"
```

## Docker 快速部署

### 一键部署

```bash
# 创建部署目录
mkdir -p ~/cli-proxy && cd ~/cli-proxy

# 创建 docker-compose.yml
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

# 下载示例配置
curl -o config.yaml https://raw.githubusercontent.com/router-for-me/CLIProxyAPIPlus/main/config.example.yaml

# 拉取并启动
docker compose pull && docker compose up -d
```

### 配置说明

启动前请编辑 `config.yaml`：

```yaml
# 基本配置示例
server:
  port: 8317

# 在此添加你的供应商配置
```

### 更新到最新版本

```bash
cd ~/cli-proxy
docker compose pull && docker compose up -d
```

## 贡献

该项目仅接受第三方供应商支持的 Pull Request。任何非第三方供应商支持的 Pull Request 都将被拒绝。

如果需要提交任何非第三方供应商支持的 Pull Request，请提交到[主线](https://github.com/router-for-me/CLIProxyAPI)版本。

## 许可证

此项目根据 MIT 许可证授权 - 有关详细信息，请参阅 [LICENSE](LICENSE) 文件。