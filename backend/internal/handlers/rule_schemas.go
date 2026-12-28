package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/ruleengine"
)

// RuleSchemas returns the metadata used by both automation and Studio editors.
// Keep action types aligned with ruleengine.Engine.executeAction.
func RuleSchemas(c *gin.Context) {
	param := func(key, kind, zh, en string, required bool) gin.H {
		return gin.H{"key": key, "type": kind, "label_zh": zh, "label_en": en, "required": required}
	}
	templateParam := func(key, kind, zh, en string, required bool) gin.H {
		value := param(key, kind, zh, en, required)
		value["hint_zh"] = "支持使用触发器提供的变量，具体字段见触发器说明，例如 {{event.user_id}}。"
		value["hint_en"] = "Use variables available from the selected trigger, such as {{event.user_id}}."
		return value
	}
	action := func(kind, zh, en string, params ...gin.H) gin.H {
		return gin.H{"type": kind, "category": "general", "label_zh": zh, "label_en": en,
			"desc_zh": zh, "desc_en": en, "requires_sender": false, "requires_chat": true, "params": params}
	}
	triggers := []gin.H{
		{"type": "message", "order": 10, "label_zh": "收到消息", "label_en": "Message received", "desc_zh": "收到群消息时", "desc_en": "When a group message is received", "has_source_message": true, "requires_chat_binding": true},
		{"type": "member_join", "order": 20, "label_zh": "成员加入", "label_en": "Member joined", "desc_zh": "新成员加入时", "desc_en": "When a member joins", "has_source_message": false, "requires_chat_binding": true},
		{"type": "member_leave", "order": 30, "label_zh": "成员离开", "label_en": "Member left", "desc_zh": "成员离开时", "desc_en": "When a member leaves", "has_source_message": false, "requires_chat_binding": true},
		{"type": "scheduled", "order": 40, "label_zh": "定时触发", "label_en": "Scheduled", "desc_zh": "按计划触发", "desc_en": "Triggered on schedule", "has_source_message": false, "requires_chat_binding": true},
	}
	for i, event := range ruleengine.SkillEvents {
		descZH := "由当前群的 " + event.SkillID + " 技能触发，仅传递群组与成员身份。"
		descEN := "Triggered by " + event.SkillID + " with group and member identity only."
		if event.Value == "skill.commerce.paid" {
			descZH = "商城订单在本群支付成功时触发；可用订单号、商品名、金额和币种，不会传递提货码或商品内容。"
			descEN = "Triggered when a store order in this group is paid. Order number, product name, amount and currency are available; pickup codes and inventory content are never passed."
		}
		triggers = append(triggers, gin.H{"type": event.Value, "order": 50 + i, "label_zh": "技能 · " + event.LabelZH, "label_en": "Skill · " + event.LabelEN, "desc_zh": descZH, "desc_en": descEN, "requires_chat_binding": true, "has_source_message": false})
	}
	for _, trigger := range triggers {
		if kind, ok := trigger["type"].(string); ok {
			trigger["template_variables"] = ruleengine.TemplateVariables(kind)
		}
	}
	command := param("command", "select", "内置命令", "Built-in command", true)
	command["options"] = ruleengine.SkillCommands
	c.JSON(http.StatusOK, gin.H{
		"version":  2,
		"triggers": triggers,
		"fields": []gin.H{
			{"value": "text", "label_zh": "消息文本", "label_en": "Message text"},
			{"value": "caption", "label_zh": "媒体说明", "label_en": "Caption"},
			{"value": "username", "label_zh": "用户名", "label_en": "Username"},
			{"value": "user_id", "label_zh": "用户 ID", "label_en": "User ID"},
			{"value": "first_name", "label_zh": "名字", "label_en": "First name"},
			{"value": "last_name", "label_zh": "姓氏", "label_en": "Last name"},
			{"value": "message_type", "label_zh": "消息类型", "label_en": "Message type"},
		},
		"operators": []gin.H{
			{"value": "contains", "label_zh": "包含", "label_en": "Contains", "needs_value": true},
			{"value": "equals", "label_zh": "等于", "label_en": "Equals", "needs_value": true},
			{"value": "regex", "label_zh": "正则匹配", "label_en": "Regex", "needs_value": true},
			{"value": "starts_with", "label_zh": "开头为", "label_en": "Starts with", "needs_value": true},
			{"value": "ends_with", "label_zh": "结尾为", "label_en": "Ends with", "needs_value": true},
			{"value": "is_empty", "label_zh": "为空", "label_en": "Is empty", "needs_value": false},
			{"value": "is_not_empty", "label_zh": "不为空", "label_en": "Is not empty", "needs_value": false},
		},
		"actions": []gin.H{
			action("call_skill", "调用技能", "Call skill", command),
			{"type": "branch", "category": "general", "label_zh": "条件分支", "label_en": "Branch", "desc_zh": "根据条件选择动作路径", "desc_en": "Choose a path based on a condition", "is_branch": true},
			action("delete_message", "删除消息", "Delete message"),
			action("reply", "回复消息", "Reply", templateParam("text", "textarea", "回复内容", "Reply text", true)),
			action("mute", "禁言用户", "Mute user", param("duration", "text", "时长", "Duration", false)),
			action("kick", "移出用户", "Kick user"),
			action("ban", "封禁用户", "Ban user"),
			action("warn", "警告用户", "Warn user", templateParam("reason", "text", "警告原因", "Warning reason", false)),
			action("send_to_chat", "发送到群组", "Send to chat", templateParam("text", "textarea", "消息内容", "Message text", true)),
			action("forward", "转发消息", "Forward message", param("target_chat", "text", "目标群组", "Target chat", true)),
			action("webhook", "调用 Webhook", "Call webhook", param("url", "text", "URL", "URL", true), templateParam("body_template", "textarea", "请求体", "Request body", false)),
			action("call_subflow", "调用子流程", "Call subflow", param("subflow_name", "text", "子流程名称", "Subflow name", true), param("version", "number", "锁定版本", "Locked version", true)),
		},
	})
}
