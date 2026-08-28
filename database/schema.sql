

CREATE TABLE IF NOT EXISTS organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id UUID REFERENCES organizations(id) ON DELETE SET NULL,
    email VARCHAR(255) UNIQUE NOT NULL,
    tier VARCHAR(50) DEFAULT 'free', -- free, pro, enterprise
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    key_hash VARCHAR(64) UNIQUE NOT NULL,
    key_prefix VARCHAR(16) NOT NULL,
    name VARCHAR(100) DEFAULT 'Default Key',
    tpm_limit BIGINT DEFAULT 20000,           -- Tokens Per Minute limit (e.g. 20k for free)
    monthly_budget BIGINT DEFAULT 1000000,    -- Monthly Token Budget (e.g. 1M tokens)
    pii_action VARCHAR(20) DEFAULT 'REDACT',   -- REDACT, BLOCK, AUDIT
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    last_used_at TIMESTAMP WITH TIME ZONE
);

CREATE TABLE IF NOT EXISTS token_budgets (
    api_key_id UUID PRIMARY KEY REFERENCES api_keys(id) ON DELETE CASCADE,
    allocated_tokens BIGINT NOT NULL DEFAULT 1000000,
    used_tokens BIGINT NOT NULL DEFAULT 0,
    reset_interval VARCHAR(20) DEFAULT 'MONTHLY',
    last_reset_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS usage_logs (
    id UUID PRIMARY KEY,
    request_id VARCHAR(64) NOT NULL,
    api_key_id VARCHAR(64),
    user_id VARCHAR(64),
    org_id VARCHAR(64),
    model VARCHAR(128) NOT NULL,
    prompt_tokens INT NOT NULL DEFAULT 0,
    completion_tokens INT NOT NULL DEFAULT 0,
    total_tokens INT NOT NULL DEFAULT 0,
    latency_ms BIGINT NOT NULL DEFAULT 0,
    cost_usd NUMERIC(10, 6) DEFAULT 0.000000,
    pii_detected_count INT DEFAULT 0,
    status_code INT NOT NULL DEFAULT 200,
    is_stream BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Optimization Indexes for high-throughput queries & Grafana dashboards
CREATE INDEX IF NOT EXISTS idx_usage_logs_created_at ON usage_logs(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_usage_logs_api_key_id ON usage_logs(api_key_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_usage_logs_model ON usage_logs(model);
CREATE INDEX IF NOT EXISTS idx_usage_logs_user_id ON usage_logs(user_id);

-- Seed initial test organization and user
INSERT INTO organizations (id, name)
VALUES ('00000000-0000-0000-0000-000000000001', 'Default Org')
ON CONFLICT (id) DO NOTHING;

INSERT INTO users (id, org_id, email, tier)
VALUES ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001', 'developer@koncrete.ai', 'free')
ON CONFLICT (email) DO NOTHING;

INSERT INTO api_keys (id, user_id, key_hash, key_prefix, name, tpm_limit, monthly_budget, pii_action)
VALUES (
    '00000000-0000-0000-0000-000000000003',
    '00000000-0000-0000-0000-000000000002',
    'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855',
    'koc_live_dev',
    'Developer Free Key',
    30000,
    500000,
    'REDACT'
) ON CONFLICT (key_hash) DO NOTHING;
