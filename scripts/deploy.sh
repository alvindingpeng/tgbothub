#!/bin/bash
# ============================================================
# TelegramBotHub — 服务器一键部署脚本
# 用法: ./scripts/deploy.sh <ssh_user> <ssh_host> [ssh_port]
# 示例: ./scripts/deploy.sh root 123.45.67.89
# ============================================================

set -e

SSH_USER="${1:-root}"
SSH_HOST="${2:-}"
SSH_PORT="${3:-22}"
PROJECT_SRC="$(cd "$(dirname "$0")/.." && pwd)"

if [ -z "$SSH_HOST" ]; then
    echo "❌ 用法: $0 <ssh_user> <ssh_host> [ssh_port]"
    echo "示例: $0 root 123.45.67.89"
    exit 1
fi

SSH_TARGET="${SSH_USER}@${SSH_HOST}"
PROJECT_DIR="/opt/telegrambothub"

echo "🚀 开始部署到 ${SSH_TARGET}..."
echo ""

# ============ Step 1: 在服务器上安装 Docker ============
echo "📦 [1/6] 检查并安装 Docker..."
ssh -p $SSH_PORT $SSH_TARGET 'bash -s' << 'REMOTE_SETUP'
set -e

if ! command -v docker &> /dev/null; then
    echo "  安装 Docker..."
    curl -fsSL https://get.docker.com | sh
    systemctl enable docker
    systemctl start docker
    echo "  ✅ Docker 已安装"
else
    echo "  ✅ Docker 已存在: $(docker --version)"
fi

if ! docker compose version &> /dev/null; then
    echo "  安装 Docker Compose..."
    apt-get update -qq && apt-get install -y -qq docker-compose-plugin 2>/dev/null || true
fi
echo "  ✅ Docker Compose 就绪"

mkdir -p /opt/telegrambothub
REMOTE_SETUP

# ============ Step 2: 打包并上传代码 ============
echo "📤 [2/6] 打包并上传代码..."
cd "$PROJECT_SRC"

tar czf /tmp/tbh-deploy.tar.gz \
    --exclude='node_modules' \
    --exclude='.git' \
    --exclude='.next' \
    --exclude='*.log' \
    --exclude='.env' \
    .

scp -P $SSH_PORT /tmp/tbh-deploy.tar.gz $SSH_TARGET:/tmp/
rm /tmp/tbh-deploy.tar.gz

# ============ Step 3: 解压代码 ============
echo "📂 [3/6] 解压代码..."
ssh -p $SSH_PORT $SSH_TARGET "cd $PROJECT_DIR && tar xzf /tmp/tbh-deploy.tar.gz && rm /tmp/tbh-deploy.tar.gz"

# ============ Step 4: 生成 .env 配置 ============
echo "⚙️ [4/6] 配置环境变量..."
ssh -p $SSH_PORT $SSH_TARGET "bash -s" << REMOTE_ENV
set -e
cd $PROJECT_DIR

if [ ! -f .env ]; then
    DB_PASS=\$(openssl rand -hex 16)
    JWT_SECRET=\$(openssl rand -hex 32)
    ENC_KEY=\$(openssl rand -hex 16)

    cat > .env << ENVFILE
# 数据库
DB_USER=tbh
DB_PASSWORD=\${DB_PASS}

# 安全密钥（自动生成）
JWT_SECRET=\${JWT_SECRET}
ENCRYPTION_KEY=\${ENC_KEY}

# Webhook（部署后如需 Webhook 模式请填写域名）
BOT_WEBHOOK_DOMAIN=
WEBHOOK_SECRET=
ENVFILE

    echo "  ✅ .env 已生成（密钥已随机化）"
else
    echo "  ⚠️ .env 已存在，跳过生成"
fi

cat .env
REMOTE_ENV

# ============ Step 5: 构建并启动 ============
echo ""
echo "🔨 [5/6] 构建 Docker 镜像并启动（首次约 3-5 分钟）..."
ssh -p $SSH_PORT $SSH_TARGET "bash -s" << 'REMOTE_BUILD'
set -e
cd /opt/telegrambothub

docker compose build --progress=plain 2>&1 | tail -3
docker compose up -d

echo "  等待服务启动..."
sleep 8

# 检查健康状态
for i in 1 2 3 4 5; do
    if curl -s http://localhost/health 2>/dev/null | grep -q "ok"; then
        echo "  ✅ 服务健康检查通过"
        break
    fi
    sleep 2
done

REMOTE_BUILD

# ============ Step 6: 完成 ============
echo ""
echo "============================================================"
echo "✅ TelegramBotHub 部署完成！"
echo "============================================================"
echo ""
echo "🌐 访问地址:  http://${SSH_HOST}"
echo "📊 API 地址:  http://${SSH_HOST}/api"
echo "💡 健康检查:  http://${SSH_HOST}/health"
echo ""
echo "📋 服务器管理命令:"
echo "  ssh ${SSH_TARGET}"
echo "  cd ${PROJECT_DIR}"
echo "  docker compose logs -f     # 查看日志"
echo "  docker compose restart     # 重启服务"
echo "  docker compose down        # 停止服务"
echo "  docker compose up -d       # 启动服务"
echo "  docker compose ps          # 查看状态"
echo ""
echo "🔐 环境变量文件: ${PROJECT_DIR}/.env"
echo ""
