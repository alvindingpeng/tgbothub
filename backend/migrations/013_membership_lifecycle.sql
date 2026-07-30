-- 013: 会员体系完善
--   1) orders 增加 period 字段（monthly/yearly），支付成功后据此计算 plan_expires_at
--   2) 补充 price_yearly / ai_assistant 权益默认值（已存在则跳过）
--   3) 一次性清理存量已过期付费用户（运行时另有惰性降级兜底）

BEGIN;

-- 1. 订单周期
ALTER TABLE orders ADD COLUMN IF NOT EXISTS period VARCHAR(16) NOT NULL DEFAULT 'monthly';

-- 2. 权益默认值（幂等）
INSERT INTO plan_features (plan, feature_key, feature_value) VALUES
    ('free',       'price_yearly', '0'),
    ('pro',        'price_yearly', '299'),
    ('enterprise', 'price_yearly', '999'),
    ('free',       'ai_assistant', 'none'),
    ('pro',        'ai_assistant', 'gpt-4o-mini'),
    ('enterprise', 'ai_assistant', 'gpt-4o')
ON CONFLICT (plan, feature_key) DO NOTHING;

-- 3. 存量过期用户降级
UPDATE users SET plan='free', plan_expires_at=NULL, updated_at=NOW()
 WHERE plan <> 'free' AND plan_expires_at IS NOT NULL AND plan_expires_at < NOW();

COMMIT;
