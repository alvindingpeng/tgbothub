#!/bin/bash
set -e
TS=$(date +%Y%m%d%H%M)
OPT=/mnt/data/tbh/opt

echo "== 1. 备份旧二进制 =="
cp $OPT/server $OPT/server.bak.$TS
cp $OPT/bot-worker $OPT/bot-worker.bak.$TS

echo "== 2. 停止后端服务 =="
systemctl stop telegrambothub

echo "== 3. 替换二进制 + 同步迁移文件 =="
mv /tmp/tbh-server $OPT/server
mv /tmp/tbh-bot-worker $OPT/bot-worker
chmod +x $OPT/server $OPT/bot-worker
cp -r /mnt/data/tbh/src-new/backend/migrations/* $OPT/migrations/ 2>/dev/null || true

echo "== 4. 启动服务 =="
systemctl start telegrambothub
sleep 3

echo "== 5. 验证 =="
systemctl is-active telegrambothub
curl -s http://127.0.0.1:8080/health && echo
curl -s -o /dev/null -w "plans HTTP %{http_code}\n" http://127.0.0.1:8080/api/plans
echo "== 最近日志 =="
journalctl -u telegrambothub -n 15 --no-pager
