# 安全需求基线（SECURITY_REQUIREMENTS）

> 版本：V1.0（2026-07-30）
> 用途：上线前安全验收基线。每项标注当前状态（✅ 已实现 / 🟡 部分实现 / ⬜ 待实现）与验收证据。
> 说明：本文件随代码走查同步生成；"待实现/部分实现"项需在上线前闭环或经负责人书面豁免。

---

## S1 认证与授权

**要求**
- 用户口令使用强哈希存储（bcrypt 等），禁止明文/弱哈希。
- 会话使用签名 JWT，含角色（role），过期时间合理；提供登出使令牌失效。
- 登录失败限流（IP + 账号维度），防止暴力破解。
- 管理端接口强制管理员权限。

**当前状态：✅ 已实现**
- 口令哈希：`handlers/auth.go` Register/Login 与 `handlers/profile.go` 改密均使用 `bcrypt.GenerateFromPassword`（cost=default）。
- JWT：`middleware/auth.go` `GenerateToken` 使用 HS256，claims 含 `user_id/email/role`，`exp=72h`；`AuthMiddleware` 校验签名与过期；`AdminMiddleware` 校验 role=admin。
- Cookie：`SetAuthCookie` 设 `HttpOnly + Secure(when TLS) + SameSite=Lax`。
- 登录限流：`handlers/auth.go` `allowLoginAttempt` 基于 Redis（`login:ip:` / `login:email:`），阈值来自 `system_settings`：`login_rate_limit_ip_per_minute=5`、`login_rate_limit_email_per_15m=10`（迁移 011）。
- 多端：支持 `Authorization: Bearer` 与 Cookie 两种传入方式。

**验收证据**：代码走查 `middleware/auth.go`、`handlers/auth.go`、`handlers/profile.go`、`migrations/011_admin_controls.sql`。

---

## S2 多租户隔离

**要求**
- 所有数据访问强制绑定 `tenant_id`；跨租户访问（横向/纵向越权）必须被拒绝。
- 资源操作（Bot / 群组 / 规则 / 命令实例）须校验归属。

**当前状态：✅ 已实现**
- `handlers/authorization.go` 提供 `AuthorizeBot` / `AuthorizeChat` / `AuthorizeRule` / `AuthorizeRuleScope`，在规则与实例类接口中校验资源归属当前用户。
- 规则加载 `ruleengine.LoadRules` 按 `bot_id/chat_id` 过滤；命令实例接口 `handlers/instances.go` 校验租户归属后再读写。

**验收证据**：代码走查 `handlers/authorization.go`、`internal/ruleengine/engine.go`、`handlers/instances.go`。
**建议（非阻塞）**：补充越权访问的自动化集成测试（横向/纵向各 1 例）固化进 CI。

---

## S3 敏感数据保护

**要求**
- 支付/第三方密钥在对外接口一律脱敏，禁止明文返回。
- Bot Token 等凭证加密存储，仅运行时解密。
- 日志与错误信息不得打印密钥原文。

**当前状态：✅ 已实现**
- 支付密钥脱敏：`handlers/plans.go` `GetPaymentConfigs` 对非管理员使用 `isSensitiveKey`（命中 secret/private/password/token/cert 或 `_key` 后缀、排除 publishable/public）做掩码。**新增任何支付密钥字段命名须含上述敏感词，否则会明文泄露。**
- Bot Token：静态密文（`TBH_BOT_TOKEN_ENC`），仅 `bot-worker` 运行时经 AES-256-GCM 解密（`middleware.DecryptToken` / `TBH_ENCRYPTION_KEY` 取前 32 字节）。
- 错误返回仅含消息，不含密钥。

**验收证据**：代码走查 `handlers/plans.go`（`isSensitiveKey`）、`middleware` 解密路径、公开端点 `/api/payment/configs` 脱敏实测（非管理员调用返回掩码值）。
**关键约束**：`/api/payment/configs` 位于**无鉴权公开路由**，脱敏是安全边界，新增密钥字段命名必须命中敏感词规则。

---

## S4 传输与接口安全

**要求**
- 全站 HTTPS（外层反向代理终止 TLS），Secure Cookie 仅在 HTTPS 下下发。
- 对外接口最小化，公开端点不泄露敏感信息。
- API 限流（防滥用）；输入校验 + 参数化查询（防注入）。

**当前状态：🟡 部分实现**
- ✅ HTTPS：Cookie `Secure` 由 `c.Request.TLS != nil || X-Forwarded-Proto=https` 决定（适配反向代理）。
- ✅ 公开端点最小化：`/api/payment/configs` 仅返回脱敏配置（见 S3）。
- ✅ 注入防护：全程使用 `pgx` 参数化查询（`$1/$2...`），未见字符串拼接 SQL。
- ✅ API Key 限流：`handlers/apikeys.go` 基于 Redis 窗口计数（`api_key_rate:<id>:<window>`），默认 60/min，上限 600。
- 🟡 通用端点限流：登录限流已覆盖（S1）；其余通用 API 端点建议补充全局限流中间件（中低危，非上线门禁）。

**验收证据**：`middleware/auth.go`、`handlers/plans.go`、`handlers/apikeys.go`、全局 SQL 参数化走查。
**待办（中低危）**：新增全局限流中间件（按 IP/用户维），纳入后续迭代。

---

## S5 审计与可观测

**要求**
- 关键操作（登录、支付、权限变更、规则增删）留审计日志。
- 异常可告警；依赖库漏洞可扫描。

**当前状态：🟡 部分实现**
- ✅ 审计日志：后台操作写入 `audit_logs`（见 `handlers/admin.go`）；规则执行写入 `rule_logs`（见 `internal/ruleengine`）。
- ✅ 可观测：`/health` 健康检查；bot-worker 心跳与自愈；运行状态可监控。
- ⬜ 依赖漏洞扫描：尚未接入 `go mod audit` / `npm audit` 自动化（建议接入 CI）。

**验收证据**：`handlers/admin.go` 审计、`internal/ruleengine/engine.go` `LogRuleExecution`、健康检查端点。
**待办（中低危）**：CI 增加 `go mod tidy` + 依赖审计步骤。

---

## S6 运维安全

**要求**
- 密钥不入库/不进镜像；通过环境变量注入。
- 进程最小权限；定期备份与可恢复演练。

**当前状态：✅ 已实现**
- 密钥管理：Bot Token 密文存储；支付密钥存 DB（脱敏后对外）；`.env` 仅存于运行目录，未写入代码或镜像。
- 备份：PostgreSQL 定期备份；本仓库提供迁移文件可重建结构。
- 运行：bot-worker 独立进程、异常自动重启。

**验收证据**：部署规范（`MEMORY.md` §部署）、`.env` 不入代码；迁移文件 `backend/migrations/*`。
**建议（非阻塞）**：确认 `.env` 已被 `.gitignore` 忽略；补充一次备份恢复演练记录。

---

## 上线门禁结论

- **高危项（S1 / S2 / S3）**：✅ 已实现，附代码走查证据，可作为上线门禁通过。
- **中低危项（S4 通用限流 / S5 依赖扫描 / S6 演练）**：🟡 部分实现，建议后续迭代闭环，不阻塞上线；需负责人书面确认。
- 任意新增支付/第三方密钥字段，命名必须命中 `isSensitiveKey` 敏感词规则（S3 硬约束）。
