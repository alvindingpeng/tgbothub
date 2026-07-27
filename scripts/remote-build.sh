#!/bin/bash
set -e
export GOPATH=/mnt/data/tbh/gopath
export GOCACHE=/mnt/data/tbh/gocache
export GOTMPDIR=/mnt/data/tbh/gotmp
export PATH=/usr/local/go/bin:$PATH
mkdir -p /mnt/data/tbh/gotmp
cd /mnt/data/tbh/src-new/backend
go build -o /tmp/tbh-server ./cmd/server
go build -o /tmp/tbh-bot-worker ./cmd/bot-worker
echo BUILD_OK
go test ./internal/ruleengine/ 2>&1 | tail -5
