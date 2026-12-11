-- ============================================================
-- Migration 0001: Initial Schema
-- ModelFlow AI V1.0 core tables
-- Generated: 2026-11-17
-- ============================================================

-- ----------------------------
-- IAM / Authentication
-- ----------------------------
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE IF NOT EXISTS iam_tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    slug TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'deleted')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS iam_users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES iam_tenants(id) ON DELETE CASCADE,
    email TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    full_name TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'operator' CHECK (role IN ('admin', 'operator', 'viewer')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, email)
);

CREATE TABLE IF NOT EXISTS iam_api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES iam_tenants(id) ON DELETE CASCADE,
    user_id UUID REFERENCES iam_users(id) ON DELETE SET NULL,
    name TEXT NOT NULL,
    key_hash TEXT NOT NULL,
    key_prefix TEXT NOT NULL,
    permissions JSONB NOT NULL DEFAULT '["chat"]',
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked', 'expired')),
    expires_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ----------------------------
-- Provider
-- ----------------------------
CREATE TABLE IF NOT EXISTS provider_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES iam_tenants(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    provider_type TEXT NOT NULL CHECK (provider_type IN ('ollama', 'openai', 'deepseek', 'openai_compatible')),
    base_url TEXT NOT NULL,
    description TEXT,
    enabled BOOLEAN NOT NULL DEFAULT true,
    health_status TEXT NOT NULL DEFAULT 'unknown' CHECK (health_status IN ('unknown', 'healthy', 'unhealthy', 'degraded')),
    last_health_check_at TIMESTAMPTZ,
    config JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS provider_credentials (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_id UUID NOT NULL REFERENCES provider_configs(id) ON DELETE CASCADE,
    credential_type TEXT NOT NULL,
    encrypted_value TEXT NOT NULL,
    key_version INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ----------------------------
-- Model Registry
-- ----------------------------
CREATE TABLE IF NOT EXISTS model_registry (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES iam_tenants(id) ON DELETE CASCADE,
    provider_id UUID NOT NULL REFERENCES provider_configs(id) ON DELETE CASCADE,
    external_model_id TEXT NOT NULL,
    display_name TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT true,
    context_window INT NOT NULL DEFAULT 4096,
    capabilities JSONB NOT NULL DEFAULT '[]',
    model_type TEXT NOT NULL DEFAULT 'chat' CHECK (model_type IN ('chat', 'embedding', 'image')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'deprecated', 'disabled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider_id, external_model_id)
);

CREATE TABLE IF NOT EXISTS model_price_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    model_id UUID NOT NULL REFERENCES model_registry(id) ON DELETE CASCADE,
    version INT NOT NULL,
    input_price_per_1k NUMERIC(20, 8) NOT NULL,
    output_price_per_1k NUMERIC(20, 8) NOT NULL,
    effective_from TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    effective_to TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (model_id, version)
);

-- ----------------------------
-- Request & Prompt
-- ----------------------------
CREATE TABLE IF NOT EXISTS request_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES iam_tenants(id) ON DELETE CASCADE,
    api_key_id UUID REFERENCES iam_api_keys(id),
    request_id TEXT NOT NULL UNIQUE,
    trace_id TEXT,
    status TEXT NOT NULL CHECK (status IN ('received', 'processing', 'succeeded', 'failed', 'partial')),
    error_code TEXT,
    error_message TEXT,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    total_duration_ms INT,
    client_ip TEXT
);

CREATE TABLE IF NOT EXISTS prompt_optimization_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id UUID NOT NULL REFERENCES request_records(id) ON DELETE CASCADE,
    run_type TEXT NOT NULL CHECK (run_type IN ('rule', 'intelligent', 'context_compress')),
    original_tokens BIGINT,
    optimized_tokens BIGINT,
    tokens_saved BIGINT,
    optimization_cost NUMERIC(20, 8) DEFAULT 0,
    status TEXT NOT NULL CHECK (status IN ('running', 'succeeded', 'failed', 'skipped', 'rolled_back')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ----------------------------
-- Router
-- ----------------------------
CREATE TABLE IF NOT EXISTS router_decisions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id UUID NOT NULL REFERENCES request_records(id) ON DELETE CASCADE,
    selected_model_id UUID NOT NULL REFERENCES model_registry(id),
    complexity_level TEXT NOT NULL CHECK (complexity_level IN ('simple', 'medium', 'complex')),
    final_score NUMERIC(8, 4),
    decision_reason TEXT,
    decided_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ----------------------------
-- Provider Call
-- ----------------------------
CREATE TABLE IF NOT EXISTS call_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id UUID NOT NULL REFERENCES request_records(id) ON DELETE CASCADE,
    router_decision_id UUID REFERENCES router_decisions(id),
    provider_id UUID NOT NULL REFERENCES provider_configs(id),
    model_id UUID NOT NULL REFERENCES model_registry(id),
    attempt_number INT NOT NULL DEFAULT 1,
    call_type TEXT NOT NULL CHECK (call_type IN ('primary', 'upgrade', 'retry')),
    status TEXT NOT NULL CHECK (status IN ('succeeded', 'failed', 'timeout', 'stream_interrupted')),
    provider_status_code INT,
    input_tokens BIGINT DEFAULT 0,
    output_tokens BIGINT DEFAULT 0,
    total_tokens BIGINT DEFAULT 0,
    latency_ms INT,
    provider_request_id TEXT,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    parent_call_id UUID REFERENCES call_records(id)
);

-- ----------------------------
-- Quality
-- ----------------------------
CREATE TABLE IF NOT EXISTS quality_results (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id UUID NOT NULL REFERENCES request_records(id) ON DELETE CASCADE,
    call_record_id UUID NOT NULL REFERENCES call_records(id) ON DELETE CASCADE,
    score NUMERIC(5, 2),
    passed BOOLEAN NOT NULL,
    failure_category TEXT,
    upgrade_decision TEXT CHECK (upgrade_decision IN ('none', 'triggered', 'accepted_with_warning')),
    evaluated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ----------------------------
-- Usage & Cost
-- ----------------------------
CREATE TABLE IF NOT EXISTS usage_ledger (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id UUID NOT NULL REFERENCES request_records(id) ON DELETE CASCADE,
    call_record_id UUID NOT NULL REFERENCES call_records(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL REFERENCES iam_tenants(id) ON DELETE CASCADE,
    model_id UUID NOT NULL REFERENCES model_registry(id),
    provider_id UUID NOT NULL REFERENCES provider_configs(id),
    input_tokens BIGINT NOT NULL DEFAULT 0,
    output_tokens BIGINT NOT NULL DEFAULT 0,
    total_tokens BIGINT NOT NULL DEFAULT 0,
    token_precision TEXT NOT NULL DEFAULT 'ESTIMATED' CHECK (token_precision IN ('PRECISE_PROVIDER', 'PRECISE_TOKENIZER', 'ESTIMATED')),
    input_cost NUMERIC(20, 8) NOT NULL DEFAULT 0,
    output_cost NUMERIC(20, 8) NOT NULL DEFAULT 0,
    total_cost NUMERIC(20, 8) NOT NULL DEFAULT 0,
    price_version_id UUID,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ----------------------------
-- Budget
-- ----------------------------
CREATE TABLE IF NOT EXISTS budget_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES iam_tenants(id) ON DELETE CASCADE UNIQUE,
    monthly_limit NUMERIC(20, 8) NOT NULL DEFAULT 0,
    current_balance NUMERIC(20, 8) NOT NULL DEFAULT 0,
    reserved_amount NUMERIC(20, 8) NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'exhausted', 'disabled')),
    period_start DATE NOT NULL DEFAULT CURRENT_DATE,
    period_end DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS budget_reservations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    budget_account_id UUID NOT NULL REFERENCES budget_accounts(id) ON DELETE CASCADE,
    request_id UUID NOT NULL REFERENCES request_records(id) ON DELETE CASCADE,
    reserved_amount NUMERIC(20, 8) NOT NULL,
    settled_amount NUMERIC(20, 8) NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'reserved' CHECK (status IN ('reserved', 'settled', 'released', 'expired')),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ----------------------------
-- Worker
-- ----------------------------
CREATE TABLE IF NOT EXISTS worker_tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_type TEXT NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}',
    priority INT NOT NULL DEFAULT 5,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'succeeded', 'failed', 'cancelled')),
    retry_count INT NOT NULL DEFAULT 0,
    max_retries INT NOT NULL DEFAULT 3,
    next_run_at TIMESTAMPTZ,
    error_message TEXT,
    locked_by TEXT,
    locked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ----------------------------
-- System Config
-- ----------------------------
CREATE TABLE IF NOT EXISTS system_configs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    config_key TEXT NOT NULL UNIQUE,
    config_value JSONB NOT NULL,
    description TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ----------------------------
-- Indexes
-- ----------------------------
CREATE INDEX IF NOT EXISTS idx_request_records_request_id ON request_records(request_id);
CREATE INDEX IF NOT EXISTS idx_request_records_status ON request_records(status);
CREATE INDEX IF NOT EXISTS idx_call_records_request_id ON call_records(request_id);
CREATE INDEX IF NOT EXISTS idx_call_records_provider_id ON call_records(provider_id);
CREATE INDEX IF NOT EXISTS idx_usage_ledger_recorded_at ON usage_ledger(recorded_at);
CREATE INDEX IF NOT EXISTS idx_usage_ledger_tenant_id ON usage_ledger(tenant_id);
CREATE INDEX IF NOT EXISTS idx_router_decisions_request_id ON router_decisions(request_id);
CREATE INDEX IF NOT EXISTS idx_quality_results_request_id ON quality_results(request_id);
CREATE INDEX IF NOT EXISTS idx_budget_reservations_status ON budget_reservations(status);
CREATE INDEX IF NOT EXISTS idx_worker_tasks_status_priority ON worker_tasks(status, priority) WHERE status = 'pending';
