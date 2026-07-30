package skills

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

func TestRenderHTMLToPNG(t *testing.T) {
	html := `<div style="font-family:'Microsoft YaHei','PingFang SC','Noto Sans CJK SC',sans-serif;font-size:18px">
  <div style="font-size:28px;font-weight:bold;color:#229ed9;margin-bottom:12px">📢 Daily Broadcast</div>
  <p>Welcome <b>Zhang San</b> to join the <span style="color:red">tech group</span>!</p>
  <p>This content supports <i>font</i>, <u>size</u> and images.</p>
</div>`
	data, err := RenderHTMLToPNG(html)
	if err != nil {
		t.Fatalf("RenderHTMLToPNG failed: %v", err)
	}
	if len(data) < 1000 {
		t.Fatalf("rendered PNG too small: %d bytes", len(data))
	}
	img, derr := png.Decode(bytes.NewReader(data))
	if derr != nil {
		t.Fatalf("decode rendered PNG failed: %v", derr)
	}
	b := img.Bounds()
	t.Logf("rendered PNG: %dx%d, %d bytes", b.Dx(), b.Dy(), len(data))
	// 宽度不应超过 800@2x=1600；高度应有合理内容且不应超过原始窗口高度 1400@2x=2800
	if b.Dx() > 1600 || b.Dy() > 2800 || b.Dy() < 40 {
		t.Fatalf("rendered PNG dimensions unreasonable: %dx%d", b.Dx(), b.Dy())
	}
	// 写出图片供人工查验
	if err := os.WriteFile("/tmp/rendertest/go_render.png", data, 0644); err != nil {
		t.Logf("could not write PNG: %v", err)
	}
}

func TestIsRichHTML(t *testing.T) {
	if !IsRichHTML("<div>hello</div>") {
		t.Fatal("expected rich html")
	}
	if !IsRichHTML("<p>hello</p>") {
		t.Fatal("expected rich html")
	}
	if IsRichHTML("plain text") {
		t.Fatal("expected plain text")
	}
}

// TestTrimWhitePadding 不依赖 Chromium，构造全白图+红点，验证裁剪确实收紧且体积变小。
func TestTrimWhitePadding(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 800; x++ {
			src.Set(x, y, color.White)
		}
	}
	src.Set(400, 300, color.RGBA{220, 20, 60, 255}) // 中心一个深红点（非白）
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatalf("encode source failed: %v", err)
	}
	out := trimWhitePadding(buf.Bytes())
	if len(out) >= len(buf.Bytes()) {
		t.Fatalf("trimWhitePadding 未减小体积: in=%d out=%d", len(buf.Bytes()), len(out))
	}
	dec, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode trimmed failed: %v", err)
	}
	b := dec.Bounds()
	t.Logf("trimmed bounds: %dx%d (source 800x600)", b.Dx(), b.Dy())
	if b.Dx() > 800 || b.Dy() > 600 {
		t.Fatalf("trimmed image larger than source: %dx%d", b.Dx(), b.Dy())
	}
	if b.Dx() > 200 || b.Dy() > 200 {
		t.Fatalf("trimmed image not tight enough: %dx%d", b.Dx(), b.Dy())
	}
}

// TestTrimWhitePaddingAllWhite 全白图应原样返回（不裁剪、不报错）。
func TestTrimWhitePaddingAllWhite(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 400; x++ {
			src.Set(x, y, color.White)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, src)
	out := trimWhitePadding(buf.Bytes())
	if len(out) != len(buf.Bytes()) {
		t.Fatalf("all-white image should be returned unchanged, in=%d out=%d", len(buf.Bytes()), len(out))
	}
}
