#!/usr/bin/env bash
# ============================================================
# TelegramBotHub — 非 Docker 重新部署脚本（针对已运行的非 Docker 服务器）
#
# 服务器现状（已实地确认，2026-07-26）:
#   - 后端二进制 : /mnt/data/tbh/opt/{server,bot-worker}  + .env + migrations/
#   - systemd    : telegrambothub (后端)  / telegrambothub-frontend (前端)
#   - 数据库     : 本机 PostgreSQL 16 (127.0.0.1:5432, db=telegrambothub)
#   - 前端       : /mnt/data/tbh/www (next start, 端口 3000)
#   - 反向代理   : nginx (/etc/nginx/sites-available/telegrambothub) -> 8080 / 3000
#
# 本脚本「替换后端二进制 + 补迁移 + 重建前端 + 重启两个服务」:
#   ✅ 复用现有 .env（同 DB 凭证 + ENCRYPTION_KEY，可解密已有 bot token、不丢数据）
#   ✅ 复用现有 PostgreSQL 数据库（迁移 006 在该库上执行）
#   ✅ 前端在服务器用现有 node_modules 重新 build（不重建库、不冲突端口）
#   ✅ 重启前自动备份后端二进制与前端 .next（回滚用）
#
# 认证: 默认 ssh 密钥 (~/.ssh/tbh_deploy)；若设 TBH_DEPLOY_PASS 则改用 plink/pscp 密码
# 用法: ./scripts/deploy-nodocker.sh <user> <host> [port]
# ============================================================
set -euo pipefail

SSH_USER="${1:-root}"
SSH_HOST="${2:?用法: $0 <user> <host> [port]}"
SSH_PORT="${3:-22}"
REMOTE="$SSH_USER@$SSH_HOST"
OPT_DIR=/mnt/data/tbh/opt
WWW_DIR=/mnt/data/tbh/www
REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
GO="${GO:-go}"

if [ -n "${TBH_DEPLOY_PASS:-}" ]; then
  run_remote() { plink -batch -pw "$TBH_DEPLOY_PASS" -P "$SSH_PORT" "$REMOTE" "$1"; }
  copy_to()   { pscp -batch -pw "$TBH_DEPLOY_PASS" -P "$SSH_PORT" "$1" "$REMOTE:$2"; }
else
  run_remote() { ssh -p "$SSH_PORT" "$REMOTE" "$1"; }
  # 用 ssh 流式传输，彻底规避 scp 协议兼容问题（OpenSSH 9+ 默认 SFTP 模式部分服务端不兼容）
  copy_to()   { cat "$1" | ssh -p "$SSH_PORT" "$REMOTE" "cat > '$2'"; }
fi

echo "🚀 部署 $REMOTE (后端 + 前端)"

# ---------- 1. 交叉编译后端 (linux/amd64) ----------
echo "📦 [1/5] 交叉编译后端二进制 (CGO_ENABLED=0 GOOS=linux)..."
( cd "$REPO_ROOT/backend" && \
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 "$GO" build -o ../dist/bot-server ./cmd/server && \
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 "$GO" build -o ../dist/bot-worker ./cmd/bot-worker )
echo "  ✅ 已构建 dist/bot-server, dist/bot-worker"

# ---------- 2. 打包前端源码 (排除 node_modules/.next/.git) ----------
echo "📦 [2/5] 打包前端源码..."
( cd "$REPO_ROOT/frontend" && tar czf /tmp/tbh-frontend.tgz \
    --exclude=node_modules --exclude=.next --exclude=.git \
    --exclude=*.log . )
echo "  ✅ 已打包 /tmp/tbh-frontend.tgz"

# ---------- 3. 上传 + 备份旧版本 ----------
echo "📤 [3/5] 上传新二进制/迁移/前端，并备份旧版本..."
run_remote "mkdir -p $OPT_DIR/migrations && cp -f $OPT_DIR/server $OPT_DIR/server.bak.\$(date +%Y%m%d%H%M) 2>/dev/null; cp -f $OPT_DIR/bot-worker $OPT_DIR/bot-worker.bak.\$(date +%Y%m%d%H%M) 2>/dev/null; echo BACKUP_DONE"
# 运行中的二进制不能直接 truncate 覆盖（Text file busy），先传到 .new 再 atomic mv
copy_to "$REPO_ROOT/dist/bot-server" "$OPT_DIR/server.new"
copy_to "$REPO_ROOT/dist/bot-worker" "$OPT_DIR/bot-worker.new"
run_remote "mv -f $OPT_DIR/server.new $OPT_DIR/server && mv -f $OPT_DIR/bot-worker.new $OPT_DIR/bot-worker && chmod +x $OPT_DIR/server $OPT_DIR/bot-worker && echo MOVED"
# 复制全部迁移文件（database.Migrate 启动时会扫描 ./migrations/*.sql 全部重跑，
# 幂等；缺任一文件（如 007_rss_feeds.sql）都会导致对应表不创建、功能运行时报错）
for m in "$REPO_ROOT"/backend/migrations/*.sql; do
  copy_to "$m" "$OPT_DIR/migrations/$(basename "$m")"
done
copy_to /tmp/tbh-frontend.tgz "/tmp/tbh-frontend.tgz"
echo "  ✅ 上传完成"

# ---------- 4. 服务器构建前端 ----------
echo "🔨 [4/5] 服务器构建前端 (next build)..."
run_remote "cp -rf $WWW_DIR/.next $WWW_DIR/.next.bak.\$(date +%Y%m%d%H%M) 2>/dev/null; cd $WWW_DIR && rm -rf .next && tar xzf /tmp/tbh-frontend.tgz && npm run build"
echo "  ✅ 前端构建完成"

# ---------- 5. 重启服务 + 健康检查 ----------
echo "🔄 [5/5] 重启服务 telegrambothub / telegrambothub-frontend ..."
run_remote "systemctl restart telegrambothub telegrambothub-frontend"
sleep 6
echo "  健康检查:"
run_remote "curl -fsS http://127.0.0.1:8080/health || echo HEALTH_FAIL"
run_remote "curl -fsS -o /dev/null -w 'frontend_http=%{http_code}\n' http://127.0.0.1:3000/ || echo FRONTEND_FAIL"

echo ""
echo "============================================================"
echo "✅ 部署完成（P1 调度器 + P1-4 RSS + P2-8 统一响应 + P3-14 CI 已上线）"
echo "🌐 访问:      http://${SSH_HOST}"
echo "📊 API:       http://${SSH_HOST}/api"
echo "💡 健康检查:  http://${SSH_HOST}/health"
echo "📋 后端日志:  ssh $REMOTE journalctl -u telegrambothub -f"
echo "📋 前端日志:  ssh $REMOTE journalctl -u telegrambothub-frontend -f"
echo "🔁 回滚后端:  ssh $REMOTE 'cp /mnt/data/tbh/opt/server.bak.* /mnt/data/tbh/opt/server && systemctl restart telegrambothub'"
echo "🔁 回滚前端:  ssh $REMOTE 'rm -rf /mnt/data/tbh/www/.next && cp -r /mnt/data/tbh/www/.next.bak.* /mnt/data/tbh/www/.next && systemctl restart telegrambothub-frontend'"
echo "============================================================"
