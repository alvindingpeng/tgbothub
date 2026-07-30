<div align="center">

# TelegramBotHub

**多租户 Telegram 机器人 SaaS 管理平台**

一个后台，统管多个 Bot、多个群组 —— 28 款开箱即用技能、可视化自动化规则引擎、会员计费体系、开放 API 与 Webhook 事件订阅。

[![CI](https://github.com/alvindingpeng/tgbothub/actions/workflows/ci.yml/badge.svg)](https://github.com/alvindingpeng/tgbothub/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&logoColor=white)
![Next.js](https://img.shields.io/badge/Next.js-16-000000?logo=nextdotjs&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-7-DC382D?logo=redis&logoColor=white)

</div>

---

## 目录

- [这是什么](#这是什么)
- [核心特性](#核心特性)
- [系统架构](#系统架构)
- [技术栈](#技术栈)
- [快速开始](#快速开始)
- [内置技能（28 款 / 123 条命令）](#内置技能28-款--123-条命令)
- [自动化规则引擎](#自动化规则引擎)
- [会员与计费体系](#会员与计费体系)
- [开放 API 与事件订阅](#开放-api-与事件订阅)
- [HTTP API 一览](#http-api-一览)
- [数据库结构](#数据库结构)
- [目录结构](#目录结构)
- [生产部署](#生产部署)
- [运维与排障](#运维与排障)
- [安全设计](#安全设计)
- [路线图](#路线图)

---

## 这是什么

TelegramBotHub 把「为每个 Telegram 机器人单独写代码、单独部署」变成「在一个网页控制台里配置」。

用户添加自己的 Bot Token 后，即可为每个 Bot 在不同群组独立开关技能、配置命令面板、编写自动化规则；平台侧提供多租户隔离、进程级高可用、会员配额与商业化能力，并通过开放 API / Webhook 与企业既有系统双向打通。

**适用对象**：社群运营团队、需要私有化部署群管能力的企业、想把群管服务做成生意的服务商。

---

## 核心特性

| 能力 | 说明 |
|---|---|
| 🤖 **多 Bot 进程隔离** | Supervisor + 每 Bot 一个独立 Worker 子进程，10s 心跳上报、异常自动重启，单 Bot 崩溃不波及其他 |
| 🧩 **28 款内置技能** | 反垃圾 / 入群验证 / 欢迎 / 警告 / 统计 / 定时消息 / RSS / AI 助手 等，共 123 条命令，按群组独立开关与配置 |
| ⚙️ **可视化规则引擎** | 触发器 → 条件 → 动作 三段式编排，零代码；支持消息、入群、退群、定时四类触发 |
| ⏰ **独立调度器** | 每 15s 主动扫描到期任务，不依赖群内消息流量；Redis 分布式锁保证多实例部署下**只触发一次** |
| 💳 **会员与配额** | free / pro / enterprise 三档，`plan_features` 统一驱动全站配额；惰性到期降级，无需 cron |
| 🔌 **开放 API** | API Key + 8 个权限域（scope），覆盖 bots / groups / skills / rules / messages / subscriptions |
| 📡 **事件订阅** | 群事件实时 Webhook 推送，HMAC-SHA256 签名、失败自动退避与停用、SSRF 防护 |
| 🎨 **富文本 / 富媒体** | 所见即所得编辑器，支持文本 + 图片 / 视频 / 文件混排下发，可渲染为图片消息 |
| 🔐 **安全基线** | Bot Token AES-256-GCM 加密落库、JWT 鉴权、多租户数据隔离、敏感操作审计日志 |
| 📊 **数据看板** | 消息趋势、活跃度、机器人运行状态与资源用量统计 |

---

## 系统架构

```
                        ┌─────────────────────────────────────────┐
   Telegram ◄──更新───► │  Nginx (:80/:443)                        │
                        │   /           → 前端 Next.js (:3000)     │
                        │   /api/*      → 后端 Supervisor (:8080)  │
                        │   /webhook/*  → 后端 Supervisor (:8080)  │
                        └───────────────────┬─────────────────────┘
                                            │
                            ┌───────────────▼────────────────┐
    企业系统 ◄──Webhook 事件─┤  Supervisor  (cmd/server)      │
    企业系统 ───开放 API───► │  · HTTP API / JWT / API Key    │
                            │  · 规则引擎 + 事件分发器        │
                            │  · 启动并监控 Bot Worker        │
                            └───┬────────────────────┬───────┘
                     IPC + 心跳 │                    │ IPC + 心跳
                          ┌─────▼─────┐        ┌─────▼─────┐
                          │ Worker A  │  ...   │ Worker N  │  ← 每 Bot 一个进程
                          │ telebot   │        │ telebot   │    (cmd/bot-worker)
                          │ 技能管线   │        │ 技能管线   │
                          └─────┬─────┘        └─────┬─────┘
                                └────────┬───────────┘
                              PostgreSQL(:5432)   Redis(:6379)
                              业务数据/审计        缓存/配额/分布式锁
```

**关键设计**

- **Supervisor**（`cmd/server`）：承载 HTTP API、规则引擎、事件分发、进程编排。
- **Worker**（`cmd/bot-worker`）：每个 Bot 一个独立 OS 进程，通过 localhost IPC 与 Supervisor 通信，10s 心跳，支持优雅关闭与指数退避重启。
- **Webhook 模式（可选）**：配置 `BOT_WEBHOOK_DOMAIN` 后由 Supervisor 统一接收 Telegram 更新并 IPC 转发给对应 Worker；未配置时 Worker 走 Long Polling。
- **水平扩展**：调度器无状态化 —— Redis `SET NX` 双层锁（每 Bot tick 锁 14s + 每规则执行锁 60s）配合 `rule_schedule_state` 幂等表，多实例部署下定时任务不重复、不漏发。

---

## 技术栈

| 层 | 技术 |
|---|---|
| 后端 | Go 1.21（toolchain 1.23）· Gin 1.10 · telebot.v3 3.3.8 · pgx/v5 5.7 · go-redis/v9 9.7 · golang-jwt/v5 |
| 前端 | Next.js 16（App Router）· React 18.3 · TypeScript · Tailwind CSS 3.4 · recharts · lucide-react · axios |
| 存储 | PostgreSQL 16 · Redis 7 |
| 部署 | systemd（裸机）/ Docker Compose · Nginx 反代 |
| CI | GitHub Actions：`go vet` + `go test -race` + 双二进制构建；前端 `tsc --noEmit` + `next build` |

---

## 快速开始

### 前置条件

Go 1.21+、Node 20+、PostgreSQL 16、Redis 7。

### 方式一：Docker Compose（最快）

```bash
git clone https://github.com/alvindingpeng/tgbothub.git
cd tgbothub
cp .env.example .env
# 编辑 .env：至少设置 JWT_SECRET 与 ENCRYPTION_KEY
docker compose up -d
```

访问 <http://localhost>，注册首个账号（首个注册用户自动成为管理员）。

### 方式二：本地开发（不用 Docker）

```bash
# 1. 准备数据库
createdb telegrambothub
redis-server &

# 2. 环境变量
cp .env.example .env   # 填 DB_*, REDIS_*, JWT_SECRET, ENCRYPTION_KEY

# 3. 后端（Supervisor 会自动拉起 bot-worker，无需手动启动）
cd backend && go run ./cmd/server

# 4. 前端
cd frontend
npm install --legacy-peer-deps
NEXT_PUBLIC_API_BASE=/api npm run dev
```

打开 <http://localhost:3000>。

### 环境变量

| 变量 | 必填 | 默认 | 说明 |
|---|:--:|---|---|
| `PORT` | | `8080` | 后端监听端口 |
| `GIN_MODE` | | `release` | Gin 运行模式 |
| `CORS_ORIGINS` | | `http://localhost:3000` | 允许的跨域来源，逗号分隔 |
| `DB_HOST` / `DB_PORT` / `DB_USER` / `DB_PASSWORD` / `DB_NAME` | ✅ | — | PostgreSQL 连接参数 |
| `REDIS_HOST` / `REDIS_PORT` | | `127.0.0.1` / `6379` | Redis 连接参数 |
| `JWT_SECRET` | ✅ | — | JWT 签名密钥，≥32 字节 |
| `ENCRYPTION_KEY` | ✅ | — | Bot Token 加密密钥，≥32 字节 |
| `BOT_WEBHOOK_DOMAIN` | | 空 | 留空走 Long Polling；填 HTTPS 域名则启用 Webhook 模式 |
| `BOT_WEBHOOK_PORT` | | `8443` | Webhook 模式端口 |
| `NEXT_PUBLIC_API_BASE` | | `/api` | 前端请求的 API 前缀 |

> ⚠️ `JWT_SECRET` 与 `ENCRYPTION_KEY` **一经投产不可更改** —— 改动会导致已存 Bot Token 无法解密、已签发 JWT 全部失效。

### 数据库迁移

启动时自动执行 `backend/migrations/*.sql`；也可手动：

```bash
make migrate
```

---

## 内置技能（28 款 / 123 条命令）

每个技能可**按「Bot × 群组」独立启用与配置**，配置表单由后端 `ConfigSchema` 声明式驱动，前端自动渲染。

<details open>
<summary><b>🛡️ 群管与安全（moderation）</b></summary>

| 技能 | ID | 说明 |
|---|---|---|
| 反垃圾 | `anti-spam` | 广告 / 链接 / 关键词识别与自动处置 |
| 防刷屏 | `anti-flood` | 单位时间消息频率限制，超限自动禁言 |
| 内容过滤 | `content-filter` | 自定义敏感词库，命中即删除并记录 |
| 告警通知 | `alert` | 异常事件推送到指定管理群 |
| 自动清理 | `auto-cleanup` | 定期清理过期消息、服务消息 |

</details>

<details open>
<summary><b>👥 成员管理（member）</b></summary>

| 技能 | ID | 说明 |
|---|---|---|
| 入群验证 | `captcha` | 新成员按钮 / 算术验证，超时自动移出 |
| 欢迎系统 | `welcome` | 富文本 / 富媒体欢迎语，支持变量占位 |
| 警告系统 | `warn-system` | 累计警告、阈值处置、警告查询与重置（8 条命令） |
| AFK 系统 | `afk` | 成员离开状态标记与自动回复 |
| 标签管理 | `tags` | 成员分组打标，支持按标签批量 @ |

</details>

<details open>
<summary><b>💬 互动与运营（engagement）</b></summary>

| 技能 | ID | 说明 |
|---|---|---|
| 智能回复 | `auto-reply` | 关键词 / 正则触发的自动应答 |
| 提醒系统 | `reminder` | 个人与群组定时提醒 |
| 投票系统 | `polls` | 群内发起投票与结果统计 |
| 抽奖系统 | `lottery` | 参与、开奖、中奖公示全流程 |
| 签到系统 | `checkin` | 每日签到 + 积分账户 |
| 翻译 | `translation` | 多语种消息翻译 |
| 天气查询 | `weather` | 城市天气实时查询 |
| 汇率查询 | `currency` | 实时汇率换算 |

</details>

<details open>
<summary><b>📄 内容与通知（content / notification / analytics / advanced）</b></summary>

| 技能 | ID | Tier | 说明 |
|---|---|:--:|---|
| 群规系统 | `rules` | free | 富文本群规发布与查阅 |
| 自定义命令 | `custom-commands` | free | 自建命令与响应内容 |
| 名言系统 | `quotes` | free | 消息收藏为语录并随机展示 |
| 媒体收藏 | `media-saver` | free | 图片 / 视频归档与检索 |
| 消息类型锁定 | `type-locks` | free | 按类型（贴纸 / 转发 / 链接等）限制发言 |
| 定时消息 | `scheduled-messages` | free | 多实例定时下发，支持配额与日限 |
| RSS 订阅 | `rss-feed` | free | 订阅源轮询并推送更新 |
| 群统计 | `stats` | free | 消息量、活跃成员、时段分布 |
| 语音转文字 | `voice-transcribe` | free | 语音消息自动转写 |
| **AI 助手** | `ai-assistant` | **pro** | GPT-4o / GPT-4o-mini 智能问答与文案生成，模型按会员档位下发 |

</details>

> 技能门槛由静态 `Tier` 与后台可调的 `system_settings.skill_min_plan.<id>` 共同决定，管理员可在后台动态调整任一技能的最低套餐要求。

---

## 自动化规则引擎

零代码「触发器 → 条件 → 动作」编排，条件可多条（AND），动作可多条（依次执行）。

| 环节 | 支持项 |
|---|---|
| **触发器** | `message`（收到消息）、`member_join`（入群）、`member_leave`（退群）、`scheduled`（定时：interval 间隔 / daily 每日定点，默认时区 Asia/Shanghai） |
| **条件字段** | `text`、`caption`、`username`、`user_id`、`first_name`、`last_name`、`message_type` |
| **匹配方式** | `contains`、`equals`、`regex`、`starts_with`、`ends_with`、`is_empty`、`is_not_empty`，均支持取反（negate） |
| **动作** | `delete_message`、`reply`、`send_to_chat`、`forward`、`mute`、`warn`、`kick`、`ban`、`webhook`（HMAC 签名回调，5s 超时） |

每次执行写入 `rule_logs`（触发类型 / 是否命中 / 执行动作 / 明细 / 时间），前端可查看执行日志。

**示例**：含广告关键词的消息 → 自动删除并警告；每日 09:00 → 向运营群推送昨日数据摘要并回调 BI 系统。

---

## 会员与计费体系

三档套餐 **free / pro / enterprise**，全站配额与功能门槛统一由 `plan_features` 表驱动（`internal/planutil` 为唯一入口）。

| 配额键 | free | pro | enterprise |
|---|:--:|:--:|:--:|
| `max_bots` | 2 | 10 | 不限（-1） |
| `max_chats` | 5 | 50 | 不限（-1） |
| `max_scheduled_messages` | 受限 | 提升 | 不限 |
| `ai_assistant` | `none` | `gpt-4o-mini` | `gpt-4o` |
| `price_monthly` / `price_yearly` | 0 | 29.9 / 299 | 99.9 / 999 |

- **惰性到期降级**：读取有效等级时检查 `users.plan_expires_at`，过期即写回 `free`，无需定时任务。
- **过期联动**：会员失效后已启用的付费技能自动停用。
- **支付渠道**：支付宝 / 微信支付 / 信用卡 / PayPal，支持月付与年付；渠道配置在管理后台可视化管理，密钥字段按命名规则自动脱敏。

> 当前 `PaymentCallback` 为通用 HMAC 验签占位实现，接入真实收款需按各服务商 SDK 补齐（见[路线图](#路线图)）。

---

## 开放 API 与事件订阅

### API Key 鉴权

在「设置 → API Key」创建密钥，请求时任选一种方式携带：

```http
X-API-Key: tbh_sk_xxxxxxxxxxxxxxxx
# 或
Authorization: Bearer tbh_sk_xxxxxxxxxxxxxxxx
```

**8 个权限域（scope）**：`read:bots`、`read:groups`、`read:skills`、`read:rules`、`write:rules`、`write:messages`、`read:subscriptions`、`write:subscriptions`。密钥可设置有效期、随时禁用或吊销，吊销后立即失效；调用受 Redis 计数限流。

### 调用示例

```bash
curl -X POST https://your-domain/api/public/messages \
  -H "X-API-Key: tbh_sk_xxx" \
  -H "Content-Type: application/json" \
  -d '{
        "bot_id": "17ec649f-...",
        "chat_id": -1001234567890,
        "text": "<b>订单已发货</b>，物流单号 SF123456",
        "parse_mode": "HTML"
      }'
```

### 事件订阅（Webhook 推送）

订阅 `member_join`、`member_leave`、`rule_matched`、`message` 四类事件，平台异步 POST 到你的 URL：

```json
{
  "event": "member_join",
  "bot_id": "17ec649f-...",
  "timestamp": 1753848000,
  "chat_id": -1001234567890,
  "user": { "id": 88888, "username": "alice", "first_name": "Alice" }
}
```

请求头携带签名，接收端用订阅 secret 校验：

```
X-Signature: sha256=<hex(hmac_sha256(secret, raw_body))>
```

**可靠性与防护**：5s 超时、订阅列表 30s 缓存、连续失败 20 次自动停用并记录 `last_error`；创建订阅时拦截指向内网 / 本机的 URL（SSRF 防护）；后台提供「测试推送」一键联调。

📖 完整文档：部署后访问 **`/docs/open-api.html`**（源码 `frontend/public/docs/open-api.html`）
🧪 可运行示例：[`docs/examples/webhook-receiver.js`](docs/examples/webhook-receiver.js)（Express 验签接收端）

---

## HTTP API 一览

<details>
<summary><b>展开完整端点列表</b></summary>

**公开**
```
GET    /health
POST   /api/auth/register | /api/auth/login | /api/auth/logout
GET    /api/plans
GET    /api/payment/configs              # 非管理员返回脱敏结果
POST   /api/payment/callback/:channel
POST   /api/webhook/:botId               # Telegram 回调
```

**需 JWT（`Authorization: Bearer <jwt>`）**
```
GET    /api/dashboard/stats | /activity | /trend | /bots
GET    /api/bots            POST /api/bots            DELETE /api/bots/:id
GET    /api/bots/:id/chats  POST /api/bots/:id/chats
POST   /api/bots/:id/toggle | /restart   GET /api/bots/:id/process
GET    /api/skills
GET    /api/bots/:id/chats/:chatId/skills
POST   /api/bots/:id/chats/:chatId/skills/:skillId/toggle
PUT    /api/bots/:id/chats/:chatId/skills/:skillId/config
GET|PUT /api/bots/:id/chats/:chatId/commands        POST .../commands/sync
GET|PUT /api/bots/:id/chats/:chatId/button-panel
GET|POST /api/bots/:id/chats/:chatId/command-instances
PUT|DELETE .../command-instances/:instanceId
GET|POST /api/rules   PUT|DELETE /api/rules/:id   POST /api/rules/:id/toggle
GET    /api/rules/:id/logs
GET    /api/api-keys  GET /api/api-keys/permissions
POST   /api/api-keys  POST /api/api-keys/:id/toggle  DELETE /api/api-keys/:id
GET|POST|PUT|DELETE /api/subscriptions   POST /api/subscriptions/:id/test
GET    /api/auth/me   PUT /api/profile   PUT /api/profile/password
GET    /api/profile/usage | /orders      POST /api/orders
```

**开放 API（API Key + scope）**
```
GET    /api/public/bots              read:bots
GET    /api/public/bots/:id/chats    read:bots
GET    /api/public/groups            read:groups
GET    /api/public/skills            read:skills
GET    /api/public/rules             read:rules
POST   /api/public/rules             write:rules
POST   /api/public/rules/:id/toggle  write:rules
DELETE /api/public/rules/:id         write:rules
POST   /api/public/messages          write:messages
GET|POST|PUT|DELETE /api/public/subscriptions   read|write:subscriptions
```

**管理员（`/api/admin`）**
```
GET|DELETE /api/admin/users   PUT /api/admin/users/:id/role | /plan
GET    /api/admin/bots | /stats | /health | /audit-logs | /orders
GET|PUT /api/admin/settings | /skills | /payment/configs
PUT    /api/admin/skills/:id | /skills/:id/commands/:cmd | /plan-features
```

**内部（仅 127.0.0.1）**
```
POST   /api/internal/heartbeat        # Worker 心跳
```

</details>

---

## 数据库结构

| 迁移 | 主要表 | 用途 |
|---|---|---|
| `001_init` | `users` `bots` `chats` `skill_instances` `message_logs` | 用户、机器人、群组、技能实例、消息流水 |
| `002_rules` | `rules` `rule_logs` `api_keys` `usage_records` `subscriptions` `tenants` | 规则引擎、开放 API、用量与租户 |
| `003_commands` | `command_settings` `button_panels` | 命令开关与按钮面板 |
| `004_user_system` | `system_settings` | 全站可调配置 |
| `005_payment_plans` | `payment_configs` `orders` `plan_features` | 支付渠道、订单、套餐配额 |
| `006_scheduled_tasks` | `scheduled_messages`* `reminders` | 定时任务（*已于 014 下线） |
| `007_rss_feeds` | `rss_feeds` | RSS 订阅源 |
| `009_audit_logs` | `audit_logs` | 敏感操作审计 |
| `012_command_instances` | `command_instances` | 命令多实例统一存储 |
| `014_skill_command_overrides` | `skill_command_overrides` | 技能命令级覆盖配置 |
| `015_checkin` | `checkin_records` `user_points` | 签到与积分 |
| `015_rule_schedule_state` | `rule_schedule_state` | 定时规则幂等状态 |
| `016_event_subscriptions` | `event_subscriptions` | Webhook 事件订阅 |

> 历史原因存在重复编号（两组 `006`/`007` 为同一次套餐改名的冗余文件，`UPDATE ... WHERE` 幂等可重跑；`014`/`015` 各有两个不同用途的文件）。`008`/`010`/`011`/`013` 仅做 `ALTER` 与数据回填。

---

## 目录结构

```
backend/
  cmd/
    server/                  Supervisor 主进程（HTTP API + 进程编排 + 调度）
    bot-worker/              每 Bot 独立 Worker 子进程
  internal/
    botengine/               多 Bot 进程管理、IPC、消息管线、规则触发
    ruleengine/              规则引擎（engine / scheduler / lock 分布式锁）
    skills/                  28 个内置技能 + 注册表 + 调度器 + 富媒体渲染
    events/                  事件订阅分发器（HMAC 推送、失败退避）
    handlers/                16 个 HTTP 处理器（auth/bots/skills/rules/admin/public…）
    planutil/                会员等级与配额统一入口（含惰性降级）
    middleware/              JWT / API Key 鉴权、Token AES 加解密
    database/                pgx 连接池、Redis 客户端、迁移执行
    config/                  环境变量加载与校验
    models/                  数据结构定义
  migrations/                SQL 迁移 001 ~ 016
frontend/
  src/app/                   Next.js App Router 页面
    page.tsx                 产品落地页
    bots/ groups/ skills/    机器人 / 群组 / 技能商店与配置
    commands/ automation/    命令面板 / 自动化规则编排
    analytics/ admin/        数据看板 / 管理后台
    settings/ profile/ upgrade/  API Key 与事件订阅 / 用户中心 / 套餐升级
  src/components/            AppShell、富文本与富媒体编辑器、技能商店区块
  src/lib/                   api / types / payment / utils
  public/docs/open-api.html  开放 API 文档
docs/examples/               企业接入示例（Webhook 接收端）
nginx/                       反向代理配置
scripts/                     部署脚本（Docker 与非 Docker）
.github/workflows/ci.yml     CI 流水线
```

---

## 生产部署

### Docker Compose

```bash
cp .env.example .env   # 配置生产参数
docker compose up -d --build
```

包含 `postgres:16-alpine`、`redis:7-alpine`、backend、frontend、`nginx:alpine` 五个服务，健康检查串联启动。详见 [`DEPLOY.md`](DEPLOY.md)。

### 裸机 + systemd

```bash
# 1. 构建
cd backend && export PATH=$PATH:/usr/local/go/bin
go build -o /opt/tbh/bin/server ./cmd/server
go build -o /opt/tbh/bin/bot-worker ./cmd/bot-worker

cd ../frontend && npm install --legacy-peer-deps
NEXT_PUBLIC_API_BASE=/api npm run build

# 2. systemd 托管
systemctl enable --now tbh-server tbh-frontend

# 3. Nginx 反代（参考 nginx/default.conf，把服务名换成 127.0.0.1）
nginx -t && systemctl reload nginx
```

> **富文本渲染为图片**需在服务器安装 Chromium 与中文字体：
> `apt-get install -y chromium fonts-noto-cjk`

### 多实例水平扩展

调度器已无状态化，可直接部署多个 Supervisor 实例共享同一套 PostgreSQL + Redis：Redis 分布式锁 + `rule_schedule_state` 幂等表保证定时规则**恰好触发一次**。

---

## 运维与排障

```bash
curl http://localhost/health          # 健康检查
journalctl -u tbh-server -f           # 后端日志（含所有 Worker）
journalctl -u tbh-frontend -f         # 前端日志
systemctl restart tbh-server          # 重启后端（会重启全部 Bot Worker）

redis-cli keys 'sched_tick_lock:*'    # 查看调度锁状态
redis-cli keys 'rule_sched_lock:*'
```

**常见问题**

| 现象 | 排查方向 |
|---|---|
| Bot 无响应 | `GET /api/bots/:id/process` 看进程状态与心跳；确认 Token 有效 |
| 定时任务不触发 | 检查 Redis 可用性与调度锁 TTL；查 `rule_schedule_state.last_run` |
| 富文本图片空白 | 服务器缺 Chromium 或 CJK 字体 |
| Webhook 推送失败 | 查 `event_subscriptions.last_error` 与 `fail_count`（≥20 会自动停用） |

---

## 安全设计

- **Bot Token**：AES-256-GCM 加密落库，仅运行时按需解密。
- **鉴权分层**：前台 JWT（HS256，72h）、开放 API 独立 API Key（scope 最小权限）、管理端二次校验、内部心跳端点仅限回环地址。
- **多租户隔离**：所有资源查询强制携带 `user_id` 归属校验。
- **Webhook 防护**：出站签名（HMAC-SHA256）+ 入站 URL SSRF 黑名单（拦截 `127.*`、`10.*`、`192.168.*`、`172.16-31.*`、`169.254.*` 等）。
- **支付密钥脱敏**：公开接口按字段名规则（含 `secret`/`private`/`password`/`token`/`cert` 或 `_key` 后缀）自动脱敏。
- **审计日志**：敏感操作留痕，管理后台可查。

详细清单见 [`SECURITY_REQUIREMENTS.md`](SECURITY_REQUIREMENTS.md)。

---

## 路线图

- [x] 多 Bot 进程管理与自愈
- [x] 28 款内置技能 + 声明式配置表单
- [x] 自动化规则引擎（含定时触发、转发、Webhook 动作）
- [x] 命令多实例与配额体系
- [x] 会员套餐、惰性降级与技能门槛联动
- [x] 富文本 / 富媒体编辑与图片渲染
- [x] 规则引擎水平扩展（Redis 分布式锁）
- [x] 开放 API（API Key + 8 scope）与事件订阅（Webhook）
- [ ] 支付网关真实接入（各服务商 SDK 与回调验签）
- [ ] 多币种支持（PayPal / 信用卡国际化）
- [ ] 更完整的自动化测试覆盖

---

## 贡献

欢迎 Issue 与 PR。提交前请确保：

```bash
cd backend  && go vet ./... && go test ./... -race
cd frontend && npx tsc --noEmit && npm run build
```

## 许可证

本仓库暂未声明开源许可证，默认保留所有权利。如需商用或二次开发请先联系仓库所有者。
