package pluginruntime

import (
	"archive/zip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Manifest struct {
	Slug        string   `json:"slug"`
	Version     string   `json:"version"`
	Entrypoint  string   `json:"entrypoint"`
	Permissions []string `json:"permissions"`
}

func ValidateManifest(m Manifest) error {
	if m.Slug == "" || m.Version == "" || m.Entrypoint == "" || strings.Contains(m.Entrypoint, "..") || filepath.IsAbs(m.Entrypoint) {
		return errors.New("invalid manifest identity or entrypoint")
	}
	allowed := map[string]bool{"telegram.send": true, "telegram.read": true, "storage.read": true, "storage.write": true, "secrets.use": true}
	for _, permission := range m.Permissions {
		if allowed[permission] || (strings.HasPrefix(permission, "network:") && len(strings.TrimPrefix(permission, "network:")) > 3 && !strings.Contains(permission, "*")) {
			continue
		}
		return errors.New("unsupported permission: " + permission)
	}
	return nil
}

type ScanReport struct {
	SHA256            string   `json:"sha256"`
	Files             int      `json:"files"`
	UncompressedBytes int64    `json:"uncompressed_bytes"`
	Safe              bool     `json:"safe"`
	Findings          []string `json:"findings"`
}

type executionWindow struct {
	mu      sync.Mutex
	started time.Time
	count   int
}

var executionWindows sync.Map

func allowExecution(key string) bool {
	now := time.Now()
	value, _ := executionWindows.LoadOrStore(key, &executionWindow{started: now})
	window := value.(*executionWindow)
	window.mu.Lock()
	defer window.mu.Unlock()
	if now.Sub(window.started) >= time.Minute {
		window.started, window.count = now, 0
	}
	if window.count >= 60 {
		return false
	}
	window.count++
	return true
}

func Verify(manifest []byte, artifactHash, publicKey, signature string) error {
	pub, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("invalid public key")
	}
	sig, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return errors.New("invalid signature")
	}
	payload := append(append([]byte{}, manifest...), []byte("\n"+artifactHash)...)
	if !ed25519.Verify(ed25519.PublicKey(pub), payload, sig) {
		return errors.New("signature verification failed")
	}
	return nil
}

func ScanZip(path string) (ScanReport, error) {
	f, err := zip.OpenReader(path)
	if err != nil {
		return ScanReport{}, err
	}
	defer f.Close()
	report := ScanReport{Safe: true}
	h := sha256.New()
	raw, err := os.ReadFile(path)
	if err != nil {
		return report, err
	}
	h.Write(raw)
	report.SHA256 = hex.EncodeToString(h.Sum(nil))
	if len(f.File) > 256 {
		report.Findings = append(report.Findings, "too many files")
	}
	for _, z := range f.File {
		report.Files++
		report.UncompressedBytes += int64(z.UncompressedSize64)
		clean := filepath.Clean(z.Name)
		if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") || strings.Contains(clean, ":") {
			report.Findings = append(report.Findings, "unsafe path: "+z.Name)
		}
		ext := strings.ToLower(filepath.Ext(clean))
		if ext == ".exe" || ext == ".dll" || ext == ".so" || ext == ".sh" || ext == ".bat" {
			report.Findings = append(report.Findings, "executable content: "+z.Name)
		}
	}
	if report.UncompressedBytes > 50<<20 {
		report.Findings = append(report.Findings, "archive exceeds 50MB")
	}
	report.Safe = len(report.Findings) == 0
	return report, nil
}

func Execute(ctx context.Context, bundleDir string, manifest Manifest, input json.RawMessage) ([]byte, time.Duration, error) {
	if !allowExecution(filepath.Clean(bundleDir)) {
		return nil, 0, errors.New("plugin execution rate limit exceeded")
	}
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return nil, 0, errors.New("bubblewrap sandbox unavailable")
	}
	entry := filepath.Join(bundleDir, manifest.Entrypoint)
	if !strings.HasPrefix(filepath.Clean(entry), filepath.Clean(bundleDir)+string(filepath.Separator)) {
		return nil, 0, errors.New("entrypoint escapes bundle")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	started := time.Now()
	args := []string{"--unshare-all", "--die-with-parent", "--new-session", "--ro-bind", bundleDir, "/plugin", "--ro-bind", "/usr", "/usr", "--ro-bind", "/bin", "/bin", "--ro-bind-try", "/lib", "/lib", "--ro-bind-try", "/lib64", "/lib64", "--proc", "/proc", "--dev", "/dev", "--chdir", "/plugin", "--setenv", "PATH", "/usr/bin:/bin", "/plugin/" + manifest.Entrypoint}
	cmd := exec.CommandContext(ctx, bwrap, args...)
	if prlimit, lookupErr := exec.LookPath("prlimit"); lookupErr == nil {
		limited := []string{"--as=268435456", "--cpu=10", "--nofile=64", "--", bwrap}
		cmd = exec.CommandContext(ctx, prlimit, append(limited, args...)...)
	}
	cmd.Stdin = strings.NewReader(string(input))
	out, err := cmd.CombinedOutput()
	return out, time.Since(started), err
}
