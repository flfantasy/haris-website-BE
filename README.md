# haris-website-BE

个人网站的后端，使用 Go 编写。前端仓库：[haris-website-FE](https://github.com/flfantasy/haris-website-FE)。

目前支持 email + password 注册和登录。用户和会话保存在进程内存中，**重启后全部丢失**。

## 本地运行

需要 Go 1.24 或更高版本。

```bash
COOKIE_SECURE=false go run ./cmd/server
```

服务默认监听 `127.0.0.1:8080`。

| 环境变量 | 默认值 | 说明 |
|---|---|---|
| `ADDR` | `127.0.0.1:8080` | 监听地址 |
| `COOKIE_SECURE` | `true` | 会话 Cookie 是否只通过 HTTPS 发送。仅在本地 HTTP 开发时设为 `false` |

## 测试

```bash
go test -race ./...
```

## 接口

请求体和响应体均为 JSON。登录状态保存在名为 `session` 的 HttpOnly Cookie 中，有效期 7 天。

| 方法 | 路径 | 说明 | 成功 |
|---|---|---|---|
| `POST` | `/api/auth/register` | 注册并登录 | `201`，返回用户 |
| `POST` | `/api/auth/login` | 登录 | `200`，返回用户 |
| `POST` | `/api/auth/logout` | 退出登录 | `204` |
| `GET` | `/api/me` | 获取当前用户 | `200`，返回用户 |
| `GET` | `/healthz` | 健康检查 | `200` |

注册和登录的请求体：

```json
{"email": "me@example.com", "password": "at least 8 characters"}
```

密码至少 8 个字符，最多 72 字节。

失败时返回 `{"error": {"code": "...", "message": "..."}}`，`code` 的取值：

| `code` | 状态码 | 含义 |
|---|---|---|
| `invalid_request` | 400 | 请求体不是合法 JSON，或超过 4 KiB |
| `invalid_email` | 400 | 邮箱格式不正确 |
| `invalid_password` | 400 | 密码长度不符合要求 |
| `invalid_credentials` | 401 | 邮箱或密码错误 |
| `unauthenticated` | 401 | 未登录，或会话已过期 |
| `cross_site_request` | 403 | 跨站请求被拒绝 |
| `email_taken` | 409 | 邮箱已注册 |
| `unsupported_media_type` | 415 | `Content-Type` 不是 `application/json` |
| `internal` | 500 | 服务端错误 |

## 目录

```text
cmd/server         程序入口和配置
internal/api       HTTP 接口
internal/auth      注册、登录和会话逻辑
internal/user      用户模型和存储
internal/session   会话模型和存储
```

接入数据库时，实现 `user.Store` 和 `session.Store` 接口，并在 `cmd/server/main.go` 中替换 `NewMemoryStore`。
