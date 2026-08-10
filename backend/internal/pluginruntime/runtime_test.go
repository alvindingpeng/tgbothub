package pluginruntime

import (
	"archive/zip"
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestVerify(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	manifest := []byte(`{"slug":"demo"}`)
	hash := "abc"
	sig := ed25519.Sign(priv, append(append([]byte{}, manifest...), []byte("\n"+hash)...))
	if err := Verify(manifest, hash, base64.StdEncoding.EncodeToString(pub), base64.StdEncoding.EncodeToString(sig)); err != nil {
		t.Fatal(err)
	}
	if Verify(manifest, "changed", base64.StdEncoding.EncodeToString(pub), base64.StdEncoding.EncodeToString(sig)) == nil {
		t.Fatal("changed artifact accepted")
	}
}

func TestScanZipRejectsTraversal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.zip")
	f, _ := os.Create(path)
	w := zip.NewWriter(f)
	z, _ := w.Create("../escape.sh")
	_, _ = z.Write([]byte("bad"))
	_ = w.Close()
	_ = f.Close()
	report, err := ScanZip(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.Safe {
		t.Fatal("unsafe archive accepted")
	}
}
