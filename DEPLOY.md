# TelegramBotHub — 部署指南

## 快速开始

### 前提条件
- 一台 Ubuntu 服务器（4核 8G+）
- SSH 访问权限
- Docker 和 Docker Compose（部署脚本会自动安装）

### 一键部署

```bash
# 在本地项目目录执行
cd /workspace/telegrambothub
./scripts/deploy.sh root 你的服务器IP

# 指定端口
./scripts/deploy.sh root ��的服务器IP 22
```

部署脚本会自动完成：
1. 在服务器上安装 Docker + Docker Compose
2. 上传项目代码
3. 生成 `.env`（随机生成 JWT 密钥和加密密钥）
4. 构建 Docker 镜像
5. 启动全部服务
6. 健康检查验证

### 手动部署

如果你想手动控制每一步：

```bash
# 1. SSH 到服务器
ssh root@你的服务器IP

# 2. 安装 Docker
curl -fsSL https://get.docker.com | sh
systemctl enable docker && systemctl start docker

# 3. 克隆或上传代码到 /opt/telegrambothub
mkdir -p /opt/telegrambothub
cd /opt/telegrambothub
# （上传代码或 git clone）

# 4. 创建 .env
cp .env.example .env
# 编辑 .env，修改 JWT_SECRET 和 ENCRYPTION_KEY 为随机值
openssl rand -hex 32  # 生成 JWT_SECRET
openssl rand -hex 16  # 生成 ENCRYPTION_KEY

# 5. 启动
docker compose up -d

# 6. 检查
curl http://localhost/health
```

## 服务架构

```
Nginx (:80)          ← 入口
├── / → Next.js (:3000)
├── /api/* → Go 后端 (:8080)
└── /health → Go 后端
    ├── PostgreSQL (:5432)
    └── Redis (:6379)
```

## 访问地址

部署完成后：
- **控制台**: `http://服务器IP`
- **API**: `http://服务器IP/api`
- **健康检查**: `http://服务器IP/health`

## 常用运维命令

```bash
# SSH 到服务器
ssh root@服务器IP
cd /opt/telegrambothub

# 查看日志
docker compose logs -f              # 全部
docker compose logs -f backend      # 仅后端
docker compose logs -f frontend     # 仅前端

# 重启服务
docker compose restart backend
docker compose restart

# 停止/启动
docker compose down
docker compose up -d

# 查看容器状态
docker compose ps

# 重新构建（代码更新后）
docker compose build
docker compose up -d
```

## 创建 Telegram Bot Token

1. 在 Telegram 中搜索 **@BotFather**
2. 发送 `/newbot`
3. 输入 bot 显示名称（如 `My Community Bot`）
4. 输入 bot 用户名（必须以 `bot` 结尾，如 `my_community_bot`）
5. 复制返回的 token（格式：`123456789:ABCdefGhIJKlmNoPQRsTUVwxyz`）
6. 在控制台 → 机器人管理 → 添加机器人 → 粘贴 token

## 绑定域名 + HTTPS（可选）

当有域名后：

```bash
# 1. DNS 解析：将域名 A 记录指向服务器 IP

# 2. SSH 到服务器，安装 certbot
apt install -y certbot python3-certbot-nginx

# 3. 获取 SSL 证书
certbot --nginx -d 你的域名.com

# 4. 修改 nginx 配置启用 HTTPS
# 编辑 /opt/telegrambothub/nginx/default.conf
# 添加 listen 443 ssl 和证书路径

# 5. 设置 Bot Webhook（可选，提升性能）
# 在 .env 中设置 BOT_WEBHOOK_DOMAIN=你的域名.com
docker compose restart backend
```

## 本地开发

```bash
# 启动数据库
make db

# 启动后端（终端1）
make dev-backend

# 启动前端（终端2）
make dev-frontend

# 访问 http://localhost:3000
```

## 环境变量说明

| 变量 | 说明 | 默认值 |
|------|------|--------|
| `DB_USER` | 数据库用户 | tbh |
| `DB_PASSWORD` | 数据库密码 | tbh_secret_2024 |
| `DB_NAME` | 数据库名 | telegrambothub |
| `JWT_SECRET` | JWT 签名密钥 | （部署时随机生成） |
| `ENCRYPTION_KEY` | Bot Token 加密密钥（32字节） | （部署时随机生成） |
| `BOT_WEBHOOK_DOMAIN` | Webhook 域名（空=用 Long Polling） | 空 |
| `GIN_MODE` | Gin 运行模式 | debug |
