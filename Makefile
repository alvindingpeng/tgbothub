.PHONY: help dev dev-backend dev-frontend db redis build up down logs migrate deploy clean

help: ## 显示帮助
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

dev: db ## 启动开发环境（DB + Redis）
	docker-compose up -d postgres redis
	@echo "✅ 基础设施已启动"
	@echo "   PostgreSQL: localhost:5432"
	@echo "   Redis:      localhost:6379"
	@echo "   运行 'make dev-backend' 和 'make dev-frontend' 启动应用"

db: ## 启动数据库
	docker-compose up -d postgres redis

dev-backend: ## 启动后端（热重载）
	cd backend && go run cmd/server/main.go

dev-frontend: ## 启动前端
	cd frontend && npm run dev

build: ## 构建 Docker 镜像
	docker-compose build

up: ## 启动全部服务（Docker）
	docker-compose up -d

down: ## 停止全部服务
	docker-compose down

logs: ## 查看日志
	docker-compose logs -f

migrate: ## 执行数据库迁移
	cd backend && go run cmd/server/main.go --migrate

deploy: ## 部署到远程服务器
	@bash scripts/deploy.sh

clean: ## 清理（删除容器和卷）
	docker-compose down -v
