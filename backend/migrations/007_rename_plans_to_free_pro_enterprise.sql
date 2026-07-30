-- 007: 将会员方案 trial / silver / gold 重命名为 free / pro / enterprise
--     并将 ai_assistant 功能开关的值从布尔 (true/false) 改为模型名 (none / gpt-4o-mini / gpt-4o)
--
-- 运行位置: 生产数据库 (与 001..006 同库)。本脚本幂等，可重复执行。
-- 注意: 本环境无数据库直连，需在拥有 DB 访问权限的服务器上执行。
--      执行前请先备份 plan_features / users / orders / system_settings 四张表。

BEGIN;

-- 1) plan_features.plan 列值重命名
UPDATE plan_features SET plan = 'free'       WHERE plan = 'trial';
UPDATE plan_features SET plan = 'pro'        WHERE plan = 'silver';
UPDATE plan_features SET plan = 'enterprise' WHERE plan = 'gold';

-- 2) ai_assistant 功能值: false -> none, true -> gpt-4o-mini
UPDATE plan_features
   SET feature_value = CASE feature_value
                         WHEN 'true'  THEN 'gpt-4o-mini'
                         WHEN 'false' THEN 'none'
                         ELSE feature_value
                       END
 WHERE feature_key = 'ai_assistant';

-- 3) users.plan 重命名
UPDATE users SET plan = 'free'       WHERE plan = 'trial';
UPDATE users SET plan = 'pro'        WHERE plan = 'silver';
UPDATE users SET plan = 'enterprise' WHERE plan = 'gold';

-- 4) orders.plan 重命名
UPDATE orders SET plan = 'free'       WHERE plan = 'trial';
UPDATE orders SET plan = 'pro'        WHERE plan = 'silver';
UPDATE orders SET plan = 'enterprise' WHERE plan = 'gold';

-- 5) system_settings
-- 5a) default_plan 值
UPDATE system_settings SET value = 'free'       WHERE key = 'default_plan' AND value = 'trial';
UPDATE system_settings SET value = 'pro'        WHERE key = 'default_plan' AND value = 'silver';
UPDATE system_settings SET value = 'enterprise' WHERE key = 'default_plan' AND value = 'gold';

-- 5b) skill_min_plan.<id> 的值（存的是方案名）
UPDATE system_settings SET value = 'free'       WHERE key LIKE 'skill_min_plan.%' AND value = 'trial';
UPDATE system_settings SET value = 'pro'        WHERE key LIKE 'skill_min_plan.%' AND value = 'silver';
UPDATE system_settings SET value = 'enterprise' WHERE key LIKE 'skill_min_plan.%' AND value = 'gold';

-- 5c) 旧版 plan_<plan>_max_* 键名重命名（键中含方案名）
--     trial -> free
INSERT INTO system_settings (key, value, updated_at)
  SELECT REPLACE(key, 'plan_trial_', 'plan_free_'), value, NOW()
  FROM system_settings WHERE key LIKE 'plan_trial_%'
  ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW();
DELETE FROM system_settings WHERE key LIKE 'plan_trial_%';

--     silver -> pro
INSERT INTO system_settings (key, value, updated_at)
  SELECT REPLACE(key, 'plan_silver_', 'plan_pro_'), value, NOW()
  FROM system_settings WHERE key LIKE 'plan_silver_%'
  ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW();
DELETE FROM system_settings WHERE key LIKE 'plan_silver_%';

--     gold -> enterprise
INSERT INTO system_settings (key, value, updated_at)
  SELECT REPLACE(key, 'plan_gold_', 'plan_enterprise_'), value, NOW()
  FROM system_settings WHERE key LIKE 'plan_gold_%'
  ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW();
DELETE FROM system_settings WHERE key LIKE 'plan_gold_%';

COMMIT;
