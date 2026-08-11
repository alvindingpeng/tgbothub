package database

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestMigrationChecksumsNormalizeLineEndings(t *testing.T) {
	lf := []byte("CREATE TABLE demo (id int);\nSELECT 1;\n")
	crlf := []byte("CREATE TABLE demo (id int);\r\nSELECT 1;\r\n")
	lfChecksum, _ := migrationChecksums(lf)
	crlfChecksum, compatible := migrationChecksums(crlf)
	if lfChecksum != crlfChecksum {
		t.Fatalf("line endings changed canonical checksum: %s != %s", lfChecksum, crlfChecksum)
	}
	legacy := sha256.Sum256(crlf)
	if len(compatible) != 1 || compatible[0] != hex.EncodeToString(legacy[:]) {
		t.Fatalf("legacy CRLF checksum was not preserved: %#v", compatible)
	}
}

func migrationFixture(t *testing.T, names ...string) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "down"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := make([]string, 0, len(names))
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("SELECT 1;"), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, path)
	}
	return dir, files
}

func TestRepositoryMigrationSet(t *testing.T) {
	dir := filepath.Clean(filepath.Join("..", "..", "migrations"))
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	if err := validateMigrationFiles(files, dir); err != nil {
		t.Fatal(err)
	}
}

func TestValidateMigrationFiles(t *testing.T) {
	dir, files := migrationFixture(t, "025_first.sql", "026_second.sql")
	for _, name := range []string{"025_first.down.sql", "026_second.down.sql"} {
		if err := os.WriteFile(filepath.Join(dir, "down", name), []byte("SELECT 1;"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := validateMigrationFiles(files, dir); err != nil {
		t.Fatalf("valid migrations rejected: %v", err)
	}
}

func TestValidateMigrationFilesRejectsDuplicateNewVersion(t *testing.T) {
	dir, files := migrationFixture(t, "025_first.sql", "025_second.sql")
	if err := os.WriteFile(filepath.Join(dir, "down", "025_first.down.sql"), []byte("SELECT 1;"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateMigrationFiles(files, dir); err == nil {
		t.Fatal("duplicate migration version was accepted")
	}
}

func TestValidateMigrationFilesRequiresDownScript(t *testing.T) {
	dir, files := migrationFixture(t, "025_first.sql")
	if err := validateMigrationFiles(files, dir); err == nil {
		t.Fatal("migration without down script was accepted")
	}
}
