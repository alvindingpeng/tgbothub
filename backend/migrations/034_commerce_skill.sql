CREATE TABLE IF NOT EXISTS commerce_stores (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE CASCADE,
    chat_id BIGINT NOT NULL,
    name TEXT NOT NULL DEFAULT 'Bot Commerce',
    currency VARCHAR(3) NOT NULL DEFAULT 'USD',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, bot_id, chat_id),
    FOREIGN KEY (bot_id, chat_id) REFERENCES chats(bot_id, id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS commerce_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    store_id UUID NOT NULL REFERENCES commerce_stores(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    sort_order INT NOT NULL DEFAULT 0,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS commerce_products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    store_id UUID NOT NULL REFERENCES commerce_stores(id) ON DELETE CASCADE,
    category_id UUID REFERENCES commerce_categories(id) ON DELETE SET NULL,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    price NUMERIC(12,2) NOT NULL CHECK (price > 0),
    currency VARCHAR(3) NOT NULL DEFAULT 'USD',
    status VARCHAR(16) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','archived')),
    per_user_limit INT NOT NULL DEFAULT 0 CHECK (per_user_limit >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS commerce_inventory_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES commerce_products(id) ON DELETE CASCADE,
    secret_ciphertext TEXT NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'available' CHECK (status IN ('available','reserved','delivered')),
    order_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    delivered_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS commerce_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_number TEXT NOT NULL UNIQUE,
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    store_id UUID NOT NULL REFERENCES commerce_stores(id) ON DELETE RESTRICT,
    product_id UUID NOT NULL REFERENCES commerce_products(id) ON DELETE RESTRICT,
    bot_id UUID NOT NULL REFERENCES bots(id) ON DELETE RESTRICT,
    chat_id BIGINT NOT NULL,
    telegram_user_id BIGINT NOT NULL,
    telegram_username TEXT NOT NULL DEFAULT '',
    product_name TEXT NOT NULL,
    amount NUMERIC(12,2) NOT NULL,
    currency VARCHAR(3) NOT NULL,
    channel VARCHAR(32) NOT NULL DEFAULT 'stripe',
    status VARCHAR(24) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','paid','paid_pending_stock','completed','expired','cancelled','refunded')),
    delivery_status VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (delivery_status IN ('pending','reserved','delivered','claimed','failed')),
    provider_session_id TEXT,
    provider_transaction_id TEXT,
    checkout_url TEXT,
    paid_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ NOT NULL DEFAULT NOW() + INTERVAL '15 minutes',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (bot_id, chat_id) REFERENCES chats(bot_id, id) ON DELETE RESTRICT
);

ALTER TABLE commerce_inventory_items
    ADD CONSTRAINT commerce_inventory_order_fk FOREIGN KEY (order_id) REFERENCES commerce_orders(id) ON DELETE SET NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_commerce_inventory_one_order
    ON commerce_inventory_items(order_id) WHERE order_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_commerce_inventory_available
    ON commerce_inventory_items(tenant_id, product_id, status, created_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_commerce_orders_provider_session
    ON commerce_orders(channel, provider_session_id) WHERE provider_session_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_commerce_orders_user
    ON commerce_orders(tenant_id, bot_id, telegram_user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS commerce_pickup_codes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE RESTRICT,
    order_id UUID NOT NULL UNIQUE REFERENCES commerce_orders(id) ON DELETE RESTRICT,
    code_hash CHAR(64) NOT NULL UNIQUE,
    code_ciphertext TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    claimed_at TIMESTAMPTZ,
    failed_attempts INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS commerce_payment_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider VARCHAR(32) NOT NULL,
    event_id TEXT NOT NULL,
    event_type TEXT NOT NULL DEFAULT '',
    order_id UUID REFERENCES commerce_orders(id) ON DELETE SET NULL,
    payload_sha256 CHAR(64) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'received',
    error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    processed_at TIMESTAMPTZ,
    UNIQUE(provider, event_id)
);
