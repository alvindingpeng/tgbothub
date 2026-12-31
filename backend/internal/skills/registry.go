package skills

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	telebot "gopkg.in/telebot.v3"
)

// ============ Skill Manifest ============

// ConfigField 定义配置项的元信息
type ConfigField struct {
	Items       []ConfigField  `json:"items,omitempty"`
	Key         string         `json:"key"`
	Label       string         `json:"label"`
	Type        string         `json:"type"` // toggle, text, textarea, number, select, array
	Default     interface{}    `json:"default"`
	Placeholder string         `json:"placeholder,omitempty"`
	Hint        string         `json:"hint,omitempty"`
	Options     []ConfigOption `json:"options,omitempty"` // for select type
	Min         *int           `json:"min,omitempty"`
	Max         *int           `json:"max,omitempty"`
	Required    bool           `json:"required,omitempty"` // 命令参数必填标记 (multi-instance 表单校验)
}

type ConfigOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// ParamSchema 命令参数的声明式描述。
// 直接复用 ConfigField 结构，使前端可复用同一套表单渲染逻辑（按 type 分派控件）。
type ParamSchema = ConfigField

type SkillManifest struct {
	ID             string        `json:"id"`
	Name           string        `json:"name"`
	NameEn         string        `json:"name_en,omitempty"`
	Description    string        `json:"description"`
	DescriptionEn  string        `json:"description_en,omitempty"`
	Category       string        `json:"category"`
	CategoryName   string        `json:"category_name"`
	CategoryNameEn string        `json:"category_name_en,omitempty"`
	Icon           string        `json:"icon"`
	Tier           string        `json:"tier"`
	Enabled        bool          `json:"enabled,omitempty"`
	MinPlan        string        `json:"min_plan,omitempty"`
	Version        string        `json:"version"`
	SecretFields   []string      `json:"secret_fields,omitempty"`
	ConfigSchema   []ConfigField `json:"config_schema"`
	Commands       []CommandMeta `json:"commands_meta"`
}

// CommandMeta 命令元信息（用于前端展示）
type CommandMeta struct {
	Name          string        `json:"name"`
	Description   string        `json:"description"`
	AdminOnly     bool          `json:"admin_only"`
	Params        []ParamSchema `json:"params,omitempty"`
	Usage         string        `json:"usage,omitempty"`
	Examples      []string      `json:"examples,omitempty"`
	MultiInstance bool          `json:"multi_instance"`
	TextContent   bool          `json:"text_content"` // 文本类命令（发送文本内容），可开启富文本模式
	RichText      bool          `json:"rich_text"`    // 富文本模式是否已开启（来自 skill_command_overrides）
}

type SkillCommand struct {
	Name          string
	Description   string
	AdminOnly     bool
	Params        []ParamSchema `json:"params,omitempty"`
	Usage         string        `json:"usage,omitempty"`
	Examples      []string      `json:"examples,omitempty"`
	MultiInstance bool          `json:"multi_instance"`
	TextContent   bool          `json:"text_content"`
	Handler       func(telebot.Context) error
}

var ErrBlocked = errors.New("message blocked by moderation")

type SkillContext struct {
	BotID              string
	ConfigRevision     string
	ChatID             int64
	Config             map[string]interface{}
	Bot                *telebot.Bot
	DB                 *pgxpool.Pool
	Redis              *redis.Client
	Logger             func(action, skill, detail string)
	LiveConfig         func(string, int64) (map[string]any, bool)
	Emit               func(string, *telebot.User)
	EmitRequired       func(string, *telebot.User) error
	OnboardingVerified bool
}

func (ctx SkillContext) emit(event string, user *telebot.User) {
	if ctx.Emit != nil && user != nil {
		ctx.Emit(event, user)
	}
}

func (ctx SkillContext) emitRequired(event string, user *telebot.User) error {
	if ctx.EmitRequired != nil && user != nil {
		return ctx.EmitRequired(event, user)
	}
	return nil
}

// ============ Skill 接口（增强版） ============

type Skill interface {
	Manifest() SkillManifest
	Commands() []SkillCommand
	Priority() int // 1-5, 越小越先执行

	// 事件处理
	HandleMessage(ctx SkillContext, msg *telebot.Message) error
	HandleCallback(ctx SkillContext, cb *telebot.Callback) error
	HandleMemberJoin(ctx SkillContext, msg *telebot.Message) error
	HandleMemberLeave(ctx SkillContext, msg *telebot.Message) error
}

// ============ Command Registry（冲突检测） ============

type CommandDef struct {
	Name        string
	SkillID     string
	Description string
	AdminOnly   bool
	Handler     func(telebot.Context) error
}

type CommandRegistry struct {
	commands map[string]*CommandDef
	prefixes map[string]string
	mu       sync.RWMutex
}

var reservedCommands = map[string]bool{
	"start": true, "help": true, "ping": true,
	"settings": true, "stats": true, "info": true,
}

func NewCommandRegistry() *CommandRegistry {
	return &CommandRegistry{
		commands: make(map[string]*CommandDef),
		prefixes: make(map[string]string),
	}
}

func (r *CommandRegistry) Register(skillID, cmdName, desc string, adminOnly bool, handler func(telebot.Context) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// 检查保留命令
	if reservedCommands[cmdName] {
		return fmt.Errorf("命令 /%s 与系统保留命令冲突", cmdName)
	}

	// 检查精确冲突
	if existing, ok := r.commands[cmdName]; ok {
		return fmt.Errorf("命令 /%s 已被技能 %s 占用", cmdName, existing.SkillID)
	}

	// 检查前缀冲突
	if idx := strings.Index(cmdName, "_"); idx > 0 {
		prefix := cmdName[:idx]
		if existingSkill, ok := r.prefixes[prefix]; ok && existingSkill != skillID {
			return fmt.Errorf("命令前缀 %s_ 已被技能 %s 占用", prefix, existingSkill)
		}
		r.prefixes[prefix] = skillID
	}

	r.commands[cmdName] = &CommandDef{
		Name:        cmdName,
		SkillID:     skillID,
		Description: desc,
		AdminOnly:   adminOnly,
		Handler:     handler,
	}
	return nil
}

func (r *CommandRegistry) Get(name string) (*CommandDef, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cmd, ok := r.commands[name]
	return cmd, ok
}

func (r *CommandRegistry) All() []CommandDef {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]CommandDef, 0, len(r.commands))
	for _, cmd := range r.commands {
		result = append(result, *cmd)
	}
	return result
}

func (r *CommandRegistry) BySkill(skillID string) []CommandDef {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []CommandDef
	for _, cmd := range r.commands {
		if cmd.SkillID == skillID {
			result = append(result, *cmd)
		}
	}
	return result
}

// ============ Skill Registry（增强版） ============

type SkillRegistry struct {
	skills      map[string]Skill
	cmdRegistry *CommandRegistry
	mu          sync.RWMutex
}

func Builtins() []Skill {
	return []Skill{
		&AntiSpam{}, &AntiFlood{}, &Captcha{}, &Welcome{}, &AutoReply{},
		&WarnSystem{}, &Stats{}, &Alert{}, &AIAssistant{}, &TypeLocks{},
		&ContentFilter{}, &Rules{}, &ScheduledMessages{}, &Reminder{}, &Polls{},
		&CustomCommands{}, &AFK{}, &Tags{}, &Translation{}, &Quotes{},
		&Lottery{}, &RSSFeed{}, &Weather{}, &Currency{}, &AutoCleanup{},
		&VoiceTranscribe{}, &MediaSaver{}, &Checkin{}, &Commerce{}, &TwoWayInbox{},
	}
}

func NewRegistry() *SkillRegistry {
	return &SkillRegistry{
		skills:      make(map[string]Skill),
		cmdRegistry: NewCommandRegistry(),
	}
}

func (r *SkillRegistry) Register(s Skill) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	skillID := s.Manifest().ID

	// 技能 ID 必须全局唯一。注意: 群规技能 ID "rules" 与 internal/ruleengine
	// 自动化规则引擎包是两个独立命名空间(后者不在本注册表登记), 不要混淆。
	if _, exists := r.skills[skillID]; exists {
		return fmt.Errorf("技能 ID %q 已被注册，请更换一个全局唯一的 ID（注意与 ruleengine 包区分）", skillID)
	}

	// 注册技能命令（带冲突检测）
	for _, cmd := range s.Commands() {
		if err := r.cmdRegistry.Register(skillID, cmd.Name, cmd.Description, cmd.AdminOnly, cmd.Handler); err != nil {
			return fmt.Errorf("注册技能 %s 的命令失败: %w", skillID, err)
		}
	}

	r.skills[skillID] = s
	return nil
}

func (r *SkillRegistry) Get(id string) (Skill, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.skills[id]
	return s, ok
}

func (r *SkillRegistry) All() []Skill {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]Skill, 0, len(r.skills))
	for _, s := range r.skills {
		result = append(result, s)
	}
	return result
}

func (r *SkillRegistry) CommandRegistry() *CommandRegistry {
	return r.cmdRegistry
}

func (r *SkillRegistry) Definitions() []SkillManifest {
	r.mu.RLock()
	defer r.mu.RUnlock()
	defs := make([]SkillManifest, 0, len(r.skills))
	for _, s := range r.skills {
		m := s.Manifest()
		// 填充命令元信息
		cmds := s.Commands()
		m.Commands = make([]CommandMeta, len(cmds))
		for i, cmd := range cmds {
			m.Commands[i] = CommandMeta{
				Name:          cmd.Name,
				Description:   cmd.Description,
				AdminOnly:     cmd.AdminOnly,
				Params:        cmd.Params,
				Usage:         cmd.Usage,
				Examples:      cmd.Examples,
				MultiInstance: cmd.MultiInstance,
				TextContent:   cmd.TextContent,
			}
		}
		// 填充分类中文名
		m.CategoryName = categoryNameMap[m.Category]
		defs = append(defs, m)
	}
	return defs
}

var categoryNameMap = map[string]string{
	"moderation":   "群管理",
	"member":       "成员管理",
	"engagement":   "互动增强",
	"content":      "内容控制",
	"analytics":    "数据分析",
	"notification": "通知推送",
	"advanced":     "高级工具",
}

// intPtr 返回 int 指针，用于 ConfigField 的 Min/Max
func intPtr(v int) *int {
	return &v
}
