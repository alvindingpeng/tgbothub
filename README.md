# TelegramBotHub (`tgbothub`)

多租户 Telegram 机器人 SaaS 管理平台。用户通过统一控制台添加自己的多个 Bot Token，为每个 Bot 在不同群组里开关内置技能、配置命令面板、编写自动化规则。后端采用「Supervisor + 每 Bot 一个 Worker 子进程」架构支撑多 Bot 并发运行。

> 仓库同时包含 Docker 部署（见 `DEPLOY.md`）与**非 Docker（裸机/原生）部署**（见下方「服务器部署（非 Docker）」）。本 README 以非 Docker 部署为主，本地开发也不需要 Docker。

---

## 技术栈

| 层 | 技术 |
|---|---|
| 后端 | Go 1.21 · Gin · pgx(PostgreSQL) · Redis · telebot.v3 |
| 前端 | Next.js 14 (App Router) · Tailwind · recharts · axios（`output: standalone`） |
| 部署 | PostgreSQL · Redis · Nginx · systemd（非 Docker）/ Docker Compose（见 `DEPLOY.md`） |

## 架构

```
                       ┌─────────────────────────────────────┐
   Telegram ◄──更新──► │  Nginx (:80)                        │
                       │   /            → 前端 (Next.js :3000)│
                       │   /api/*       → 后端 Supervisor :8080│
                       │   /webhook/*    → 后端 Supervisor :8080│
                       └───────────────┬─────────────────────┘
                                        │
                          ┌─────────────▼──────────────┐
                          │  Supervisor (server) :8080  │
                          │  · HTTP API / JWT / 管理    │
                          │  · 启动&监控 Worker 子进程   │
                          │  · 接收 Webhook 并 IPC 转发  │
                          └───┬───────────────┬──────────┘
                   IPC+心跳   │               │   IPC+心跳
                          ┌───▼────┐       ┌───▼────┐
                          │Worker A│ ...   │Worker N│  (每 Bot 一个进程)
                          │telebot │       │telebot │
                          └───┬────┘       └───┬────┘
                              └──────┬─────────┘
                            PostgreSQL(:5432)  Redis(:6379)
```

要点：
- **Supervisor**（`cmd/server`）负责 HTTP API、DB/Redis、启动/监控所有 Bot Worker。
- **Worker**（`cmd/bot-worker`）是每个 Bot 的独立进程，通过 IPC(localhost HTTP) + 10s 心跳向 Supervisor 汇报，支持优雅关闭。
- **Webhook 模式（可选）**：配置 `BOT_WEBHOOK_DOMAIN` 后，Supervisor 向 Telegram 注册 Webhook，收到更新后通过 IPC 转发给对应 Worker（`bot.ProcessUpdate`），Worker 不再 Long Polling。未配置时默认 Long Polling。
- **调度器**（`skills/scheduler.go`）每 15s 主动扫描到期任务（定时消息/提醒/RSS/成员数），不依赖消息流量。

## 目录结构

```
backend/
  cmd/server/        Supervisor 主进程
  cmd/bot-worker/    每 Bot 的 Worker 子进程
  internal/
    botengine/       多 Bot 进程管理 + 消息管线 + 规则触发
    ruleengine/      自动化规则引擎（消息/入群/退群触发）
    skills/          29 个内置技能（anti-spam, rules, welcome, ai ...）
    handlers/        HTTP API 处理器
    database/        pgx 连接 + 迁移
    middleware/      JWT / Token 加密
  migrations/        SQL 迁移 001~007
frontend/            Next.js 控制台
nginx/               Nginx 反代配置
scripts/deploy.sh    Docker 一键部署脚本
DEPLOY.md            Docker 部署指南
```

---

## 本地开发（非 Docker）

前置：Go 1.21+、Node 22+、本地 PostgreSQL 与 Redis。

```bash
# 1. 基础设施（可用 Docker 仅跑 PG/Redis，或本地安装）
#    PostgreSQL 建库：createdb telegrambothub
#    Redis：redis-server

# 2. 配置环境变量
cp .env.example .env
# 编辑 .env：填 DB_*, REDIS_*, JWT_SECRET, ENCRYPTION_KEY

# 3. 后端
cd backend
go run ./cmd/server          # 另开终端：go run ./cmd/bot-worker（由 Supervisor 自动拉起，通常无需手动）

# 4. 前端
cd frontend
npm install --legacy-peer-deps
NEXT_PUBLIC_API_BASE=/api npm run dev

# 访问 http://localhost:3000
```

## 服务器部署（非 Docker）

以服务器 `194.59.204.87`（Debian）为例，二进制原生运行（不依赖 Docker）。

### 1. 安装系统依赖

```bash
apt-get update
apt-get install -y postgresql redis-server nginx
# Go（后端编译）：下载官方 1.21.x
cd /tmp && curl -fsSL https://go.dev/dl/go1.21.13.linux-amd64.tar.gz | tar -C /usr/local -xz
# Node 22（前端运行，standalone 只需运行时）：
curl -fsSL https://deb.nodesource.com/setup_22.x | bash - && apt-get install -y nodejs
```

### 2. 初始化数据库

```bash
sudo -u postgres psql <<'SQL'
CREATE USER tbh WITH PASSWORD '你的强密码';
CREATE DATABASE telegrambothub OWNER tbh;
SQL
```

### 3. 上传代码并生成 .env

代码放到 `/opt/telegrambothub`。`.env` 示例（变量名必须与后端 `internal/config` 一致）：

```
DB_HOST=127.0.0.1
DB_PORT=5432
DB_USER=tbh
DB_PASSWORD=你的强密码
DB_NAME=telegrambothub
REDIS_HOST=127.0.0.1
REDIS_PORT=6379
JWT_SECRET=$(openssl rand -hex 32)
ENCRYPTION_KEY=$(openssl rand -hex 16)
WEBHOOK_SECRET=$(openssl rand -hex 16)
# BOT_WEBHOOK_DOMAIN=你的域名   # 可选：开启 Webhook 模式（需 HTTPS 域名）
PORT=8080
```

> `JWT_SECRET`/`ENCRYPTION_KEY` 一旦生成并投入使用**不可更改**，否则已存 Bot Token 无法解密、已签发 JWT 失效。

### 4. 构建后端

```bash
cd /opt/telegrambothub/backend
export PATH=$PATH:/usr/local/go/bin
go build -o /opt/telegrambothub/bin/server ./cmd/server
go build -o /opt/telegrambothub/bin/bot-worker ./cmd/bot-worker
```

### 5. 构建前端（standalone）

```bash
cd /opt/telegrambothub/frontend
npm install --legacy-peer-deps
NEXT_PUBLIC_API_BASE=/api npm run build
# 复制静态资源到 standalone 输出
cp -r .next/static .next/standalone/.next/static
cp -r public .next/standalone/public
```

### 6. systemd 服务

`/etc/systemd/system/tbh-server.service`（注意 `EnvironmentFile` 指向 `.env`，Worker 会继承这些变量）：

```ini
[Unit]
Description=TelegramBotHub Supervisor
After=network.target postgresql.service redis-server.service

[Service]
WorkingDirectory=/opt/telegrambothub/backend
EnvironmentFile=/opt/telegrambothub/.env
ExecStart=/opt/telegrambothub/bin/server
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

`/etc/systemd/system/tbh-frontend.service`：

```ini
[Unit]
Description=TelegramBotHub Frontend (Next.js standalone)
After=network.target

[Service]
WorkingDirectory=/opt/telegrambothub/frontend/.next/standalone
Environment=PORT=3000
Environment=HOSTNAME=0.0.0.0
Environment=NODE_ENV=production
ExecStart=/usr/bin/node /opt/telegrambothub/frontend/.next/standalone/server.js
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

```bash
systemctl daemon-reload
systemctl enable --now tbh-server tbh-frontend
```

### 7. Nginx 反代

`/etc/nginx/sites-enabled/telegrambothub.conf`（与 `nginx/default.conf` 等价，去掉 Docker 服务名改用 127.0.0.1）：

```nginx
server {
    listen 80;
    server_name _;
    client_max_body_size 10m;

    location / {
        proxy_pass http://127.0.0.1:3000;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection 'upgrade';
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_cache_bypass $http_upgrade;
    }
    location /api/ {
        proxy_pass http://127.0.0.1:8080/api/;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
    location /health {
        proxy_pass http://127.0.0.1:8080/health;
    }
    location /webhook/ {
        proxy_pass http://127.0.0.1:8080/api/webhook/;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

```bash
ln -sf /etc/nginx/sites-enabled/telegrambothub.conf /etc/nginx/conf.d/ 2>/dev/null || true
nginx -t && systemctl reload nginx
```

### 8. 验证

```bash
curl http://localhost/health      # {"status":"ok",...}
curl http://localhost/api/plans    # 公开接口
```

控制台：http://服务器IP  ·  API：http://服务器IP/api

---

## 内置技能（29 个）

anti-spam, anti-flood, captcha, welcome, auto-reply, warn-system, stats, alert, ai-assistant, type-locks, content-filter, rules, scheduled-messages, reminder, polls, custom-commands, afk, tags, translation, quotes, lottery, rss-feed, weather, currency, auto-cleanup, voice-transcribe, media-saver …（详见 `registry.go`）

## 已实现 vs 待完善

**已实现（扎实）**：多 Bot 进程管理、技能系统、消息触发规则引擎、调度器、Dashboard 真实统计、JWT/Token 加密、Webhook 转发（可选）。

**已知待完善（截至本版本）**
- 支付/计费为演示态（下单即升级，未接真实网关）；`payment_configs` upsert 有 bug —— 见 `handlers/plans.go`。
- 邮箱验证 / 密码重置 / 审计日志未实现。
- 测试覆盖较薄（重点逻辑已补 `ruleengine` 单测）。

## 常用运维

```bash
journalctl -u tbh-server -f     # 后端日志
journalctl -u tbh-frontend -f   # 前端日志
systemctl restart tbh-server    # 重启后端（会重启所有 Bot Worker）
systemctl restart tbh-frontend  # 重启前端
```
