-- Commercial billing: immutable payment events, invoices and provider checkout state.

ALTER TABLE orders ADD COLUMN IF NOT EXISTS provider_session_id TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS provider_transaction_id TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS checkout_url TEXT;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();
CREATE UNIQUE INDEX IF NOT EXISTS idx_orders_provider_session
  ON orders(channel,provider_session_id) WHERE provider_session_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_orders_provider_transaction
  ON orders(channel,provider_transaction_id) WHERE provider_transaction_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_orders_tenant_created ON orders(tenant_id,created_at DESC);

CREATE TABLE IF NOT EXISTS payment_events (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), provider TEXT NOT NULL, event_id TEXT NOT NULL,
 event_type TEXT NOT NULL, payload_sha256 TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'received',
 order_id UUID REFERENCES orders(id) ON DELETE SET NULL, error TEXT NOT NULL DEFAULT '',
 received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), processed_at TIMESTAMPTZ,
 UNIQUE(provider,event_id)
);

CREATE TABLE IF NOT EXISTS invoices (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
 order_id UUID NOT NULL UNIQUE REFERENCES orders(id) ON DELETE RESTRICT, invoice_number TEXT NOT NULL UNIQUE,
 status TEXT NOT NULL CHECK(status IN('open','paid','void')), amount NUMERIC(12,2) NOT NULL,
 currency TEXT NOT NULL, period_start TIMESTAMPTZ, period_end TIMESTAMPTZ,
 issued_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), paid_at TIMESTAMPTZ, metadata JSONB NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS idx_invoices_tenant_issued ON invoices(tenant_id,issued_at DESC);

ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS provider TEXT;
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS provider_subscription_id TEXT;
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS cancelled_at TIMESTAMPTZ;
