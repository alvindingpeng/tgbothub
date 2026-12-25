package skills

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	telebot "gopkg.in/telebot.v3"
)

// IsRichHTML 判断内容是否为富文本 HTML（含常见标签）
func IsRichHTML(s string) bool {
	if !strings.Contains(s, "<") {
		return false
	}
	tags := []string{"<div", "<p", "<span", "<font", "<b", "<i", "<u",
		"<img", "<h1", "<h2", "<h3", "<br", "<strong", "<em", "<a ", "<ul", "<ol", "<table", "<section"}
	for _, t := range tags {
		if strings.Contains(s, t) {
			return true
		}
	}
	return false
}

// StripHTML 去除 HTML 标签，作为渲染失败时的纯文本回退
func StripHTML(s string) string {
	re := regexp.MustCompile(`(?s)<[^>]*>`)
	return strings.TrimSpace(re.ReplaceAllString(s, ""))
}

// RenderHTMLToPNG 使用无头 Chromium 将 HTML 渲染为 PNG 图片。
// Chromium headless=new 在部分系统上首次截图可能尺寸异常，因此内置最多 3 次重试。
func RenderHTMLToPNG(html string) ([]byte, error) {
	executable := os.Getenv("TBH_CHROMIUM")
	if executable == "" {
		executable = "chromium"
	}
	chrome, err := exec.LookPath(executable)
	if err != nil {
		if executable != "chromium" {
			return nil, fmt.Errorf("TBH_CHROMIUM: %w", err)
		}
		if chrome, err = exec.LookPath("chromium-browser"); err != nil {
			return nil, fmt.Errorf("未找到 chromium: %w", err)
		}
	}

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		raw, stderr, err := renderHTMLToPNGOnce(chrome, html)
		if err == nil {
			img, derr := png.Decode(bytes.NewReader(raw))
			if derr != nil {
				lastErr = fmt.Errorf("第 %d 次渲染结果无法解码 PNG: %w\nstderr: %s", attempt+1, derr, stderr)
			} else {
				b := img.Bounds()
				// 有效截图至少应达到设置的窗口宽度（800px @ scale 2 = 1600px）的 1/4、高度的 1/10；
				// 低于此阈值视为异常，触发重试。
				if b.Dx() >= 400 && b.Dy() >= 140 {
					return trimWhitePadding(raw), nil
				}
				lastErr = fmt.Errorf("第 %d 次渲染尺寸异常: %dx%d (预期约 1600x2800 左右)\nstderr: %s", attempt+1, b.Dx(), b.Dy(), stderr)
			}
		} else {
			lastErr = fmt.Errorf("第 %d 次渲染失败: %w", attempt+1, err)
		}
		// 在重试前稍作退让，让 Chromium 内部资源释放
		if attempt < 2 {
			time.Sleep(500 * time.Millisecond)
		}
	}
	return nil, fmt.Errorf("chromium 渲染失败（已重试 3 次）: %w", lastErr)
}

func renderHTMLToPNGOnce(chrome, html string) ([]byte, string, error) {
	dir, err := os.MkdirTemp("", "tbh-render-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(dir)

	doc := fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8">
<style>
  *{box-sizing:border-box;margin:0;padding:0;}
  body{font-family:-apple-system,"Segoe UI",Roboto,"Helvetica Neue","PingFang SC","Microsoft YaHei",Arial,sans-serif;font-size:16px;line-height:1.6;color:#111;background:#fff;padding:24px;width:800px;word-wrap:break-word;overflow-wrap:break-word;}
  img{max-width:100%%;height:auto;border-radius:8px;margin:8px 0;display:block;}
  a{color:#229ed9;}
</style></head><body>%s</body></html>`, html)

	htmlPath := filepath.Join(dir, "content.html")
	if err := os.WriteFile(htmlPath, []byte(doc), 0644); err != nil {
		return nil, "", err
	}

	pngPath := filepath.Join(dir, "out.png")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, chrome,
		"--headless",
		"--no-sandbox",
		"--disable-gpu",
		"--disable-dev-shm-usage",
		"--hide-scrollbars",
		"--force-device-scale-factor=2",
		"--window-size=800,1400",
		"--user-data-dir="+filepath.Join(dir, "profile"),
		"--screenshot="+pngPath,
		"file://"+htmlPath,
	)
	// 避免 env 中出现两个 HOME；手动构造确保 HOME 被覆盖为临时目录
	env := make([]string, 0, len(os.Environ())+1)
	homeSet := false
	for _, e := range os.Environ() {
		if strings.HasPrefix(e, "HOME=") {
			env = append(env, "HOME="+dir)
			homeSet = true
		} else {
			env = append(env, e)
		}
	}
	if !homeSet {
		env = append(env, "HOME="+dir)
	}
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, stderr.String(), fmt.Errorf("chromium 执行失败: %w", err)
	}

	raw, err := os.ReadFile(pngPath)
	if err != nil {
		return nil, stderr.String(), err
	}
	if len(raw) < 500 {
		return nil, stderr.String(), fmt.Errorf("chromium 返回图片过小 (%d bytes): %s", len(raw), stderr.String())
	}
	return raw, stderr.String(), nil
}

// trimWhitePadding 去除 PNG 四周接近白色的留白（保留 12px 边距），使发出去的图片更紧凑。
// RGB 任一通道低于 0xfa(250/255) 视为非白，能正确容纳抗锯齿边缘与浅色背景块。
func trimWhitePadding(src []byte) []byte {
	img, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		return src
	}
	b := img.Bounds()
	const whiteThreshold = 0xfa << 8
	isWhite := func(c color.Color) bool {
		r, g, bl, _ := c.RGBA()
		return r >= whiteThreshold && g >= whiteThreshold && bl >= whiteThreshold
	}
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X-1, b.Min.Y-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if !isWhite(img.At(x, y)) {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	// 整张都是白的，不做裁剪
	if maxX < minX || maxY < minY {
		return src
	}
	pad := 12
	minX = max(b.Min.X, minX-pad)
	minY = max(b.Min.Y, minY-pad)
	maxX = min(b.Max.X-1, maxX+pad)
	maxY = min(b.Max.Y-1, maxY+pad)

	sub := image.NewRGBA(image.Rect(minX, minY, maxX+1, maxY+1))
	draw.Draw(sub, sub.Bounds(), img, image.Point{X: minX, Y: minY}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, sub); err != nil {
		return src
	}
	// 极端情况下裁剪后反而膨胀（理论上不会），回退原图
	if len(buf.Bytes()) >= len(src) {
		return src
	}
	return buf.Bytes()
}

// SendRichContent 发送富文本内容：
//   - 若内容为富文本 HTML，则渲染成图片作为照片发送；
//   - 否则按原文本（可带 markup）发送，保持向后兼容。
func SendRichContent(ctx SkillContext, chat *telebot.Chat, html string, opts *telebot.SendOptions) (*telebot.Message, error) {
	if ctx.Bot == nil {
		return nil, fmt.Errorf("bot 未初始化")
	}
	if opts == nil {
		opts = &telebot.SendOptions{}
	}
	if IsRichHTML(html) {
		png, err := RenderHTMLToPNG(html)
		if err == nil && len(png) > 0 {
			return ctx.Bot.Send(chat, &telebot.Photo{File: telebot.FromReader(bytes.NewReader(png))}, opts)
		}
		// 渲染失败回退为去标签文本
		return ctx.Bot.Send(chat, StripHTML(html), opts)
	}
	return ctx.Bot.Send(chat, html, opts)
}

// RichMediaItem 富文本编辑器产出的单条媒体（图片/视频/附件链接）
type RichMediaItem struct {
	Type    string `json:"type"`    // image | video | file
	URL     string `json:"url"`     // 远程链接
	Caption string `json:"caption"` // 该条媒体的说明
}

// RichMediaPayload 富文本编辑器的结构化内容
// 由前端 RichMediaEditor 产出，例如：
//
//	{"text":"大家好","media":[{"type":"image","url":"https://.../a.jpg","caption":"合影"}]}
type RichMediaPayload struct {
	Text  string          `json:"text"`
	Media []RichMediaItem `json:"media"`
}

// SendRichMedia 将结构化富文本内容作为真实 Telegram 媒体发送：
//   - text 作为首条媒体的 caption，若无媒体则作为普通消息发送；
//   - image -> 照片，video -> 视频，file -> 文档（均使用远程链接，Telegram 服务端下载）。
//
// payload 应为 RichMediaEditor 产出的 JSON 字符串；若无法解析（例如旧版 HTML），
// 则整体作为纯文本发送，保持向后兼容。
func SendRichMedia(ctx SkillContext, chat *telebot.Chat, payload string, markup *telebot.ReplyMarkup) error {
	if ctx.Bot == nil {
		return fmt.Errorf("bot 未初始化")
	}
	var p RichMediaPayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		// 非 JSON（旧版 HTML 或纯文本）→ 降级为文本发送
		_, e := ctx.Bot.Send(chat, payload, markup)
		return e
	}
	text := strings.TrimSpace(p.Text)
	hasMedia := false
	for _, m := range p.Media {
		if strings.TrimSpace(m.URL) != "" {
			hasMedia = true
			break
		}
	}
	if !hasMedia {
		if text != "" {
			_, e := ctx.Bot.Send(chat, text, markup)
			return e
		}
		return nil
	}
	first := true
	for _, m := range p.Media {
		url := strings.TrimSpace(m.URL)
		if url == "" {
			continue
		}
		cap := ""
		if first {
			if text != "" {
				cap = text
			}
			first = false
		}
		var sendErr error
		switch strings.ToLower(strings.TrimSpace(m.Type)) {
		case "video":
			_, sendErr = ctx.Bot.Send(chat, &telebot.Video{
				File:    telebot.File{FileURL: url},
				Caption: cap,
			})
		case "file", "document", "attachment":
			_, sendErr = ctx.Bot.Send(chat, &telebot.Document{
				File:    telebot.File{FileURL: url},
				Caption: cap,
			})
		default: // image 及其它按图片处理
			_, sendErr = ctx.Bot.Send(chat, &telebot.Photo{
				File:    telebot.File{FileURL: url},
				Caption: cap,
			})
		}
		if sendErr != nil {
			// 单条失败不阻塞其余；记录并返回首个错误
			return fmt.Errorf("发送媒体(%s)失败: %w", m.Type, sendErr)
		}
	}
	// 若文本尚未作为 caption 发送（没有任何媒体成功发送）则补发文本
	if text != "" && first {
		_, e := ctx.Bot.Send(chat, text, markup)
		return e
	}
	return nil
}
