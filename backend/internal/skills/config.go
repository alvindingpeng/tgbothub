package skills

import (
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
)

// ValidateConfig checks values against fields exposed by the skill editor.
func ValidateConfig(manifest SkillManifest, config map[string]interface{}) error {
	if manifest.ID == "rules" && config["force_accept"] == true && config["show_on_join"] == false {
		return fmt.Errorf("force_accept: 强制确认需开启入群显示群规")
	}
	if manifest.ID == "rules" && config["link_warn_system"] == true && config["force_accept"] != true {
		return fmt.Errorf("link_warn_system: 关联警告需开启强制确认")
	}
	fields := make(map[string]ConfigField, len(manifest.ConfigSchema))
	for _, field := range manifest.ConfigSchema {
		fields[field.Key] = field
		if field.Required && (config[field.Key] == nil || strings.TrimSpace(getString(config, field.Key)) == "" && (field.Type == "text" || field.Type == "textarea" || field.Type == "richtext")) {
			return fmt.Errorf("%s: 必填", field.Key)
		}
	}
	for key, value := range config {
		field, ok := fields[key]
		if !ok {
			return fmt.Errorf("unknown config field %q", key)
		}
		if (key == "api_base" || key == "api_url") && value != "" {
			address, _ := value.(string)
			u, err := url.Parse(address)
			if err != nil || !credentialEndpoint(u) {
				return fmt.Errorf("%s: 请使用不包含凭据的 HTTPS 服务地址", key)
			}
		}
		if key == "timezone" {
			zone, _ := value.(string)
			if _, err := time.LoadLocation(zone); err != nil || zone == "" || zone == "Local" {
				return fmt.Errorf("timezone: 无效时区")
			}
		}
		valid := false
		switch field.Type {
		case "toggle":
			_, valid = value.(bool)
		case "number":
			n, ok := number(value)
			valid = ok && !math.IsNaN(n) && !math.IsInf(n, 0) && (key == "temperature" || math.Trunc(n) == n)
			if valid && field.Min != nil && n < float64(*field.Min) {
				return fmt.Errorf("%s: 最小值 %d", key, *field.Min)
			}
			if valid && field.Max != nil && n > float64(*field.Max) {
				return fmt.Errorf("%s: 最大值 %d", key, *field.Max)
			}
		case "select":
			v, ok := value.(string)
			for _, option := range field.Options {
				valid = valid || ok && v == option.Value
			}
		case "text", "textarea", "richtext":
			_, valid = value.(string)
		case "array":
			items, ok := value.([]any)
			valid = ok && (!field.Required || len(items) > 0) && len(items) <= 200
			if valid && key == "commands" && len(items) > getIntConfig(config, "max_commands", 20) {
				return fmt.Errorf("commands: 超过最大命令数")
			}
			if valid {
				for i, item := range items {
					if len(field.Items) == 0 {
						if v, ok := item.(string); !ok || strings.TrimSpace(v) == "" {
							return fmt.Errorf("%s[%d]: 需要非空文本", key, i)
						}
						continue
					}
					obj, ok := item.(map[string]any)
					if !ok {
						return fmt.Errorf("%s[%d]: 需要对象", key, i)
					}
					if err := ValidateConfig(SkillManifest{ConfigSchema: field.Items}, obj); err != nil {
						return fmt.Errorf("%s[%d].%w", key, i, err)
					}
					if key == "commands" {
						name := getString(obj, "name")
						if reservedCommands[name] || len(name) > 64 || strings.ContainsAny(name, " /\t\n\r") {
							return fmt.Errorf("commands[%d].name: 无效命令名", i)
						}
					}
				}
			}
		default:
			return fmt.Errorf("unsupported config field type %q", field.Type)
		}
		if !valid {
			return fmt.Errorf("%s: 值或类型无效", key)
		}
	}
	return nil
}

func credentialEndpoint(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == ""
}

func number(value interface{}) (float64, bool) {
	switch n := value.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

// NormalizeConfig keeps Telegram command updates authoritative for pre-schema rows.
func NormalizeConfig(id string, cfg map[string]any) {
	move := func(from, to string) {
		if v, ok := cfg[from]; ok {
			cfg[to] = v
			delete(cfg, from)
		}
	}
	switch id {
	case "anti-flood":
		move("message_limit", "max_messages")
		move("action", "punish_action")
		if n, ok := number(cfg["duration_minutes"]); ok {
			cfg["punish_duration"] = n * 60
			delete(cfg, "duration_minutes")
		}
	case "warn-system":
		move("warn_limit", "max_warns")
		move("warn_action", "punish_action")
		move("auto_expire_days", "warn_expire_days")
		if n, err := parseDuration(getString(cfg, "warn_duration")); err == nil {
			cfg["punish_duration"] = n * 60
			delete(cfg, "warn_duration")
		}
	case "captcha":
		move("timeout_seconds", "timeout")
		move("welcome_after_pass", "welcome_after")
	case "welcome":
		if n, ok := number(cfg["welcome_delay"]); ok {
			cfg["auto_delete"] = n > 0
			if n > 0 {
				cfg["auto_delete_delay"] = n
			}
			delete(cfg, "welcome_delay")
		}
	case "auto-reply":
		move("reply_mode", "match_mode")
		if cfg != nil && cfg["rules"] == nil {
			cfg["rules"] = []any{}
		}
	}
}
