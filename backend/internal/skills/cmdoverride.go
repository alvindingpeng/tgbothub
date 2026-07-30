package skills

// cmdoverride.go 命令级配置覆盖（skill_command_overrides 表）
//
// 管理后台可对每个技能命令单独配置：说明(description)、用法(usage)、示例(examples)
// 以及文本类命令的富文本模式开关(rich_text)。
//
// - ApplyCommandOverrides: 把数据库覆盖合并进 SkillManifest 列表（API 出口统一调用）。
//   富文本开关开启时，同时把该命令 Params 中的 textarea 参数翻转为 richtext 类型，
//   前端多实例表单会自动渲染富文本编辑器。
// - CommandRichTextEnabled: 运行时（bot-worker 发送路径）查询某命令是否开启富文本，
//   带 60 秒本地缓存，避免每条消息都打数据库。

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CommandOverride 单条命令的覆盖配置
type CommandOverride struct {
	Description *string
	Usage       *string
	Examples    []string
	RichText    bool
}

// LoadCommandOverrides 读取全部命令覆盖，key 为 "<skillID>/<command>"
func LoadCommandOverrides(ctx context.Context, db *pgxpool.Pool) map[string]CommandOverride {
	result := make(map[string]CommandOverride)
	if db == nil {
		return result
	}
	rows, err := db.Query(ctx,
		`SELECT skill_id, command_name, description, usage, examples, rich_text
		 FROM skill_command_overrides`)
	if err != nil {
		return result
	}
	defer rows.Close()
	for rows.Next() {
		var skillID, cmdName string
		var desc, usage *string
		var examplesJSON []byte
		var richText bool
		if err := rows.Scan(&skillID, &cmdName, &desc, &usage, &examplesJSON, &richText); err != nil {
			continue
		}
		ov := CommandOverride{Description: desc, Usage: usage, RichText: richText}
		if len(examplesJSON) > 0 {
			_ = json.Unmarshal(examplesJSON, &ov.Examples)
		}
		result[skillID+"/"+cmdName] = ov
	}
	return result
}

// ApplyCommandOverrides 将数据库覆盖合并进技能清单（就地修改副本并返回）。
func ApplyCommandOverrides(ctx context.Context, db *pgxpool.Pool, defs []SkillManifest) []SkillManifest {
	overrides := LoadCommandOverrides(ctx, db)
	if len(overrides) == 0 {
		return defs
	}
	for di := range defs {
		for ci := range defs[di].Commands {
			cmd := &defs[di].Commands[ci]
			ov, ok := overrides[defs[di].ID+"/"+cmd.Name]
			if !ok {
				continue
			}
			if ov.Description != nil && *ov.Description != "" {
				cmd.Description = *ov.Description
			}
			if ov.Usage != nil && *ov.Usage != "" {
				cmd.Usage = *ov.Usage
			}
			if len(ov.Examples) > 0 {
				cmd.Examples = ov.Examples
			}
			if ov.RichText {
				cmd.RichText = true
				// 富文本模式下，把 textarea 参数翻转为 richtext，前端自动渲染富媒体编辑器
				for pi := range cmd.Params {
					if cmd.Params[pi].Type == "textarea" {
						cmd.Params[pi].Type = "richtext"
						cmd.Params[pi].Hint = "富文本模式已开启：可在编辑框中添加文本、图片链接、视频链接、附件链接，发送时作为真实媒体发送"
					}
				}
			}
		}
	}
	return defs
}

// ============ 运行时富文本开关查询（带缓存） ============

type richTextCacheEntry struct {
	enabled bool
	expires time.Time
}

var (
	richTextCache   = make(map[string]richTextCacheEntry)
	richTextCacheMu sync.Mutex
)

const richTextCacheTTL = 60 * time.Second

// CommandRichTextEnabled 查询某命令是否开启富文本模式（60s 缓存）。
// db 为 nil 或查询失败时返回 false（保持纯文本行为）。
func CommandRichTextEnabled(db *pgxpool.Pool, skillID, command string) bool {
	if db == nil {
		return false
	}
	key := skillID + "/" + command
	now := time.Now()

	richTextCacheMu.Lock()
	if e, ok := richTextCache[key]; ok && now.Before(e.expires) {
		richTextCacheMu.Unlock()
		return e.enabled
	}
	richTextCacheMu.Unlock()

	var enabled bool
	err := db.QueryRow(context.Background(),
		`SELECT rich_text FROM skill_command_overrides WHERE skill_id=$1 AND command_name=$2`,
		skillID, command).Scan(&enabled)
	if err != nil {
		enabled = false // 无记录或查询失败均视为未开启
	}

	richTextCacheMu.Lock()
	richTextCache[key] = richTextCacheEntry{enabled: enabled, expires: now.Add(richTextCacheTTL)}
	richTextCacheMu.Unlock()
	return enabled
}

// InvalidateRichTextCache 管理后台保存后清除本进程缓存（bot-worker 进程靠 TTL 自然过期）。
func InvalidateRichTextCache(skillID, command string) {
	richTextCacheMu.Lock()
	delete(richTextCache, skillID+"/"+command)
	richTextCacheMu.Unlock()
}
