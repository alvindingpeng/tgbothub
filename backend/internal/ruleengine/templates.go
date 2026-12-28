package ruleengine

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	telebot "gopkg.in/telebot.v3"
)

var eventPlaceholder = regexp.MustCompile(`\{\{\s*event\.([a-zA-Z0-9_.]+)\s*\}\}`)

func hasActor(trigger string) bool {
	return trigger == TriggerMessage || trigger == TriggerMemberJoin || trigger == TriggerMemberLeave || SkillFor(trigger, SkillEvents) != ""
}

func TemplateVariables(trigger string) []string {
	variables := []string{"event.trigger_type", "event.chat_id"}
	if hasActor(trigger) {
		variables = append(variables, "event.user_id", "event.username", "event.first_name", "event.last_name")
		if trigger == TriggerMessage || trigger == TriggerMemberJoin || trigger == TriggerMemberLeave {
			variables = append(variables, "event.message_id")
		}
	}
	switch trigger {
	case TriggerMessage:
		variables = append(variables, "event.text", "event.caption", "event.message_type")
	case "skill.commerce.paid":
		variables = append(variables, "event.order_number", "event.product_name", "event.amount", "event.currency")
	}
	return variables
}

func eventTemplateValues(trigger string, msg *telebot.Message, supplied map[string]interface{}) map[string]string {
	values := map[string]string{"trigger_type": trigger}
	if msg != nil {
		if msg.Chat != nil {
			values["chat_id"] = fmt.Sprint(msg.Chat.ID)
		}
		if (trigger == TriggerMessage || trigger == TriggerMemberJoin || trigger == TriggerMemberLeave) && msg.ID > 0 {
			values["message_id"] = fmt.Sprint(msg.ID)
		}
		if trigger == TriggerMessage {
			values["text"], values["caption"], values["message_type"] = msg.Text, msg.Caption, getMessageType(msg)
		}
		if hasActor(trigger) && msg.Sender != nil {
			values["user_id"] = fmt.Sprint(msg.Sender.ID)
			values["username"], values["first_name"], values["last_name"] = msg.Sender.Username, msg.Sender.FirstName, msg.Sender.LastName
		}
	}
	if trigger == "skill.commerce.paid" {
		for _, key := range []string{"order_number", "product_name", "amount", "currency"} {
			if value, ok := supplied[key]; ok {
				values[key] = eventString(value)
			}
		}
	}
	return values
}

func resolveEventTemplate(text string, values map[string]string) (string, error) {
	var resolveErr error
	result := eventPlaceholder.ReplaceAllStringFunc(text, func(match string) string {
		if resolveErr != nil {
			return match
		}
		key := eventPlaceholder.FindStringSubmatch(match)[1]
		value, ok := values[key]
		if !ok {
			resolveErr = fmt.Errorf("unsupported event variable: event.%s", key)
			return match
		}
		return value
	})
	return result, resolveErr
}

func resolveJSONTemplate(raw string, values map[string]string) (string, error) {
	var body interface{}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		return "", fmt.Errorf("webhook body template must be valid JSON: %w", err)
	}
	if _, ok := body.(map[string]interface{}); !ok {
		return "", fmt.Errorf("webhook body template must be a JSON object")
	}
	resolved, err := resolveJSONValue(body, values)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(resolved)
	return string(encoded), err
}

func resolveJSONValue(value interface{}, values map[string]string) (interface{}, error) {
	switch current := value.(type) {
	case string:
		return resolveEventTemplate(current, values)
	case []interface{}:
		for index, item := range current {
			resolved, err := resolveJSONValue(item, values)
			if err != nil {
				return nil, err
			}
			current[index] = resolved
		}
	case map[string]interface{}:
		for key, item := range current {
			resolved, err := resolveJSONValue(item, values)
			if err != nil {
				return nil, err
			}
			current[key] = resolved
		}
	}
	return value, nil
}

func resolveActionTemplates(action Action, values map[string]string) (Action, error) {
	if action.Config == nil {
		return action, nil
	}
	config := make(map[string]interface{}, len(action.Config))
	for key, value := range action.Config {
		config[key] = value
	}
	for _, key := range []string{"text", "reason"} {
		if text, ok := config[key].(string); ok {
			resolved, err := resolveEventTemplate(text, values)
			if err != nil {
				return action, err
			}
			config[key] = resolved
		}
	}
	if action.Type == "webhook" {
		if body, ok := config["body_template"].(string); ok && strings.TrimSpace(body) != "" {
			resolved, err := resolveJSONTemplate(body, values)
			if err != nil {
				return action, err
			}
			config["body_template"] = resolved
		}
	}
	action.Config = config
	return action, nil
}

func ValidateActionTemplates(actions []Action, trigger string) []ActionIssue {
	allowed := make(map[string]bool)
	for _, variable := range TemplateVariables(trigger) {
		allowed[strings.TrimPrefix(variable, "event.")] = true
	}
	var issues []ActionIssue
	var inspectText func(string, string)
	inspectText = func(text, nodeID string) {
		for _, match := range eventPlaceholder.FindAllStringSubmatch(text, -1) {
			if !allowed[match[1]] {
				issues = append(issues, ActionIssue{Code: "unavailable_event_variable", Message: "Event variable is not available for this trigger: event." + match[1], NodeID: nodeID, Severity: "error"})
			}
		}
	}
	var inspectJSON func(interface{}, string)
	inspectJSON = func(value interface{}, nodeID string) {
		switch current := value.(type) {
		case string:
			inspectText(current, nodeID)
		case []interface{}:
			for _, item := range current {
				inspectJSON(item, nodeID)
			}
		case map[string]interface{}:
			for _, item := range current {
				inspectJSON(item, nodeID)
			}
		}
	}
	var walk func([]Action)
	walk = func(list []Action) {
		for index, action := range list {
			nodeID := getStringConfig(action.Config, "node_id", fmt.Sprintf("action-%d", index))
			for _, key := range []string{"text", "reason"} {
				if value, ok := action.Config[key].(string); ok {
					inspectText(value, nodeID)
				}
			}
			if body, ok := action.Config["body_template"].(string); ok {
				if strings.TrimSpace(body) != "" {
					var value interface{}
					if err := json.Unmarshal([]byte(body), &value); err != nil {
						issues = append(issues, ActionIssue{Code: "invalid_body_template", Message: "Webhook body template must be valid JSON", NodeID: nodeID, Severity: "error"})
					} else if _, ok := value.(map[string]interface{}); !ok {
						issues = append(issues, ActionIssue{Code: "invalid_body_template", Message: "Webhook body template must be a JSON object", NodeID: nodeID, Severity: "error"})
					} else {
						inspectJSON(value, nodeID)
					}
				}
			}
			if action.Branch != nil {
				walk(action.Branch.Then)
				walk(action.Branch.Else)
			} else if action.Type == "if" {
				branch, _, err := branchForAction(action)
				if err == nil {
					walk(branch.Then)
					walk(branch.Else)
				}
			}
		}
	}
	walk(actions)
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].NodeID == issues[j].NodeID {
			return issues[i].Message < issues[j].Message
		}
		return issues[i].NodeID < issues[j].NodeID
	})
	return issues
}
