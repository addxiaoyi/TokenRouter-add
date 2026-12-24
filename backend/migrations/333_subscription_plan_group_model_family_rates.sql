-- 订阅套餐按模型家族的专属计费倍率：plan + group + model_family + rate。
-- 结算优先级：家族倍率 > 分组倍率（subscription_plan_groups.rate_multiplier）> 默认倍率。
-- model_family 取值：gpt（GPT/Codex）、claude、domestic（DeepSeek/GLM/Kimi/MiniMax）、
-- grok、other（未分类）。没有对应行时沿用分组倍率。

CREATE TABLE IF NOT EXISTS subscription_plan_group_model_family_rates (
	plan_id BIGINT NOT NULL REFERENCES subscription_plans(id) ON DELETE CASCADE,
	group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
	model_family VARCHAR(32) NOT NULL CHECK (model_family IN ('gpt', 'claude', 'domestic', 'grok', 'other')),
	rate_multiplier DECIMAL(20,8) NOT NULL CHECK (rate_multiplier > 0),
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	PRIMARY KEY (plan_id, group_id, model_family)
);

CREATE INDEX IF NOT EXISTS idx_subscription_plan_group_model_family_rates_group_id
	ON subscription_plan_group_model_family_rates(group_id);

COMMENT ON TABLE subscription_plan_group_model_family_rates IS '套餐在该分组下按模型家族使用订阅额度时的专属计费倍率；优先级高于分组倍率。';
