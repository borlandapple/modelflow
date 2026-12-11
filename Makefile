# 全局 vendor 模式：依赖完全由 vendor/ 锁定，构建不需要网络。
export GOFLAGS := -mod=vendor

.PHONY: dev stop ollama web frontend-build build test test-race test-web lint migrate rollback seed seed-local tidy clean

dev:
	cd deployments && docker compose up -d --build

stop:
	cd deployments && docker compose down

ollama:
	cd deployments && docker compose --profile ollama up -d ollama

# 前端安装依赖并构建产物（web/dist，nginx 挂载源）
web:
	npm --prefix web install
	npm --prefix web run build

frontend-build:
	npm --prefix web run build

build:
	go build -o bin/modelflow-api ./cmd/api
	go build -o bin/modelflow-worker ./cmd/worker
	go build -o bin/modelflow-migrate ./cmd/migrate
	@echo "Build complete: bin/modelflow-api, bin/modelflow-worker, bin/modelflow-migrate"

# 本地测试（Windows 无 cgo，不带 -race）
test:
	go test ./...

# CI/Linux 竞态检测（需 cgo）
test-race:
	CGO_ENABLED=1 go test -race ./...

# 前端测试（Vitest）；与 Go test 分开，避免 Node 未安装时误报
test-web:
	cd web && npm test

lint:
	golangci-lint run ./...

migrate:
	go run ./cmd/migrate --action=migrate

rollback:
	go run ./cmd/migrate --action=rollback

# seed 通过 docker cp 进容器执行（容器内没有挂载 migrations）
seed:
	docker cp migrations/seed_admin.sql modelflow-postgres:/tmp/seed_admin.sql
	docker exec -i modelflow-postgres psql -U modelflow -d modelflow -f /tmp/seed_admin.sql

seed-local:
	docker exec -i modelflow-postgres psql -U modelflow -d modelflow < migrations/seed_admin.sql

tidy:
	go mod tidy && go mod vendor

clean:
	rm -rf bin/
	rm -f coverage.out
	cd deployments && docker compose down -v --remove-orphans
	@echo "Cleaned up."
