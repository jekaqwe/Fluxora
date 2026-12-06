-- Premium subscription foundation. Provider webhooks are the only trusted payment writer.
CREATE TABLE IF NOT EXISTS user_subscriptions (
 id BIGSERIAL PRIMARY KEY,user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 plan_code VARCHAR(40) NOT NULL DEFAULT 'premium',
 status VARCHAR(24) NOT NULL DEFAULT 'inactive' CHECK(status IN('inactive','trialing','active','past_due','cancelled','expired')),
 provider VARCHAR(32) NOT NULL DEFAULT 'yookassa',provider_customer_id TEXT,provider_subscription_id TEXT,
 current_period_start TIMESTAMPTZ,current_period_end TIMESTAMPTZ,cancel_at_period_end BOOLEAN NOT NULL DEFAULT FALSE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
CREATE INDEX IF NOT EXISTS user_subscriptions_owner_status_idx ON user_subscriptions(user_id,status,current_period_end DESC);
CREATE UNIQUE INDEX IF NOT EXISTS user_subscriptions_provider_id_idx ON user_subscriptions(provider,provider_subscription_id) WHERE provider_subscription_id IS NOT NULL;
CREATE TABLE IF NOT EXISTS subscription_payments(
 id BIGSERIAL PRIMARY KEY,user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 subscription_id BIGINT REFERENCES user_subscriptions(id) ON DELETE SET NULL,provider VARCHAR(32) NOT NULL DEFAULT 'yookassa',
 provider_payment_id TEXT NOT NULL,idempotency_key TEXT NOT NULL,amount_minor BIGINT NOT NULL CHECK(amount_minor>0),
 currency CHAR(3) NOT NULL DEFAULT 'RUB',status VARCHAR(24) NOT NULL CHECK(status IN('pending','succeeded','canceled','refunded')),
 paid_at TIMESTAMPTZ,created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 UNIQUE(provider,provider_payment_id),UNIQUE(provider,idempotency_key));
CREATE INDEX IF NOT EXISTS subscription_payments_owner_created_idx ON subscription_payments(user_id,created_at DESC);
CREATE TABLE IF NOT EXISTS subscription_webhook_events(
 id BIGSERIAL PRIMARY KEY,provider VARCHAR(32) NOT NULL,event_id TEXT NOT NULL,event_type TEXT NOT NULL,
 received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),processed_at TIMESTAMPTZ,processing_error TEXT,UNIQUE(provider,event_id));
CREATE TABLE IF NOT EXISTS subscription_plans(
 code VARCHAR(40) PRIMARY KEY,title VARCHAR(80) NOT NULL,amount_minor BIGINT NOT NULL CHECK(amount_minor>=0),
 currency CHAR(3) NOT NULL DEFAULT 'RUB',period_days INTEGER NOT NULL CHECK(period_days>0),
 active BOOLEAN NOT NULL DEFAULT TRUE,entitlements JSONB NOT NULL DEFAULT '{}'::jsonb,updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
INSERT INTO subscription_plans(code,title,amount_minor,currency,period_days,entitlements)
VALUES('premium','Fluxora Premium',22900,'RUB',30,'{"ai_agent":true,"expanded_accounts":true,"expanded_products":true,"family_accounts":true,"expanded_goals":true,"custom_interface":true,"bank_sync":true}'::jsonb)
ON CONFLICT(code) DO UPDATE SET title=EXCLUDED.title,amount_minor=EXCLUDED.amount_minor,currency=EXCLUDED.currency,
period_days=EXCLUDED.period_days,entitlements=EXCLUDED.entitlements,updated_at=NOW();
