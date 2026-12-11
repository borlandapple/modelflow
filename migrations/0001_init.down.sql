-- Rollback 0001: Drop all tables created by 0001_init.up.sql
-- WARNING: This will destroy all data!
--
-- 修复（F2-5）：原文件 DROP 了 17 张从未由 0001 up 创建的表，并删除 schema_migrations
-- 自身；回滚到 0001 后 migrate.go:82-94 还要 DELETE FROM schema_migrations，会因表不存在
-- 抛 relation does not exist。本文件只 DROP 0001 up 真正创建的表；迁移跟踪表由框架独占管理。
-- 注意：后续迁移（0002+）必须先按逆序回滚，本脚本才会被执行。

DROP TABLE IF EXISTS quality_results CASCADE;
DROP TABLE IF EXISTS call_records CASCADE;
DROP TABLE IF EXISTS router_decisions CASCADE;
DROP TABLE IF EXISTS prompt_optimization_runs CASCADE;
DROP TABLE IF EXISTS request_records CASCADE;
DROP TABLE IF EXISTS usage_ledger CASCADE;
DROP TABLE IF EXISTS model_price_versions CASCADE;
DROP TABLE IF EXISTS model_registry CASCADE;
DROP TABLE IF EXISTS provider_credentials CASCADE;
DROP TABLE IF EXISTS provider_configs CASCADE;
DROP TABLE IF EXISTS iam_api_keys CASCADE;
DROP TABLE IF EXISTS iam_users CASCADE;
DROP TABLE IF EXISTS budget_reservations CASCADE;
DROP TABLE IF EXISTS budget_accounts CASCADE;
DROP TABLE IF EXISTS worker_tasks CASCADE;
DROP TABLE IF EXISTS system_configs CASCADE;
DROP TABLE IF EXISTS iam_tenants CASCADE;

-- schema_migrations 由 migrate.go 独占：回滚框架在每次 down 后 DELETE 对应版本行，
-- 不在此处 DROP（否则 DELETE 报错，且再次 up 无法追踪）。

DROP EXTENSION IF EXISTS "pgcrypto";
