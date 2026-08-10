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
	"time"
)

type Manifest struct {
	Slug        string   `json:"slug"`
	Version     string   `json:"version"`
	Entrypoint  string   `json:"entrypoint"`
	Permissions []string `json:"permissions"`
}

type ScanReport struct {
	SHA256            string   `json:"sha256"`
	Files             int      `json:"files"`
	UncompressedBytes int64    `json:"uncompressed_bytes"`
	Safe              bool     `json:"safe"`
	Findings          []string `json:"findings"`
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
	cmd := exec.CommandContext(ctx, bwrap, "--unshare-all", "--die-with-parent", "--new-session", "--ro-bind", bundleDir, "/plugin", "--ro-bind", "/usr", "/usr", "--ro-bind", "/bin", "/bin", "--ro-bind-try", "/lib", "/lib", "--ro-bind-try", "/lib64", "/lib64", "--proc", "/proc", "--dev", "/dev", "--chdir", "/plugin", "--setenv", "PATH", "/usr/bin:/bin", "/plugin/"+manifest.Entrypoint)
	cmd.Stdin = strings.NewReader(string(input))
	out, err := cmd.CombinedOutput()
	return out, time.Since(started), err
}
