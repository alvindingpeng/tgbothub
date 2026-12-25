package skills

import telebot "gopkg.in/telebot.v3"

// Preview uses pure runtime selectors only. Nil means validation only, not a simulated success.
func Preview(skill Skill, cfg map[string]any, text string) []string {
	switch s := skill.(type) {
	case *AutoReply:
		if rule := s.match(cfg, text); rule != nil {
			return rule.Replies
		}
	case *CustomCommands:
		if cmd := s.match(cfg, text); cmd != nil {
			return []string{cmd.Response}
		}
	case *Welcome:
		if text == "" {
			text = "示例群"
		}
		return []string{demoWelcome(cfg, text)}
	case *Rules:
		if getBoolConfig(cfg, "show_on_join", true) {
			return []string{s.getRulesText(SkillContext{Config: cfg})}
		}
	case *TypeLocks:
		if locked := s.detectLockedType(cfg, &telebot.Message{Text: text}); locked != "" {
			return []string{locked}
		}
	case *AIAssistant:
		if question := aiQuestion(&telebot.Message{Text: text, Sender: &telebot.User{}}, ""); question != "" {
			return []string{question}
		}
	default:
		return nil
	}
	return []string{}
}
