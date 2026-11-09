package skills

import telebot "gopkg.in/telebot.v3"

type TwoWayInbox struct{}

func (*TwoWayInbox) Manifest() SkillManifest {
	return SkillManifest{ID: "two-way-inbox", Name: "双向私聊", NameEn: "Two-way Inbox", Description: "将用户私聊转发给运营人员，并通过回复原消息完成可靠回传", DescriptionEn: "Relay private messages to an operator and route replies back reliably", Category: "advanced", Icon: "messages-square", Tier: "pro", MinPlan: "pro", Version: "1.0.0"}
}
func (*TwoWayInbox) Commands() []SkillCommand                               { return nil }
func (*TwoWayInbox) Priority() int                                          { return 5 }
func (*TwoWayInbox) HandleMessage(SkillContext, *telebot.Message) error     { return nil }
func (*TwoWayInbox) HandleCallback(SkillContext, *telebot.Callback) error   { return nil }
func (*TwoWayInbox) HandleMemberJoin(SkillContext, *telebot.Message) error  { return nil }
func (*TwoWayInbox) HandleMemberLeave(SkillContext, *telebot.Message) error { return nil }
