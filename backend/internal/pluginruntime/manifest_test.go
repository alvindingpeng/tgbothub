package pluginruntime

import "testing"

func TestValidateManifestPermissions(t *testing.T) {
	tests := []struct {
		name string
		m    Manifest
		ok   bool
	}{
		{"allowed", Manifest{Slug: "welcome", Version: "1.0.0", Entrypoint: "main", Permissions: []string{"telegram.send", "network:api.example.com"}}, true},
		{"wildcard network", Manifest{Slug: "bad", Version: "1", Entrypoint: "main", Permissions: []string{"network:*"}}, false},
		{"path escape", Manifest{Slug: "bad", Version: "1", Entrypoint: "../main"}, false},
		{"unknown permission", Manifest{Slug: "bad", Version: "1", Entrypoint: "main", Permissions: []string{"host.root"}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidateManifest(tt.m) == nil; got != tt.ok {
				t.Fatalf("ValidateManifest success=%v, want %v", got, tt.ok)
			}
		})
	}
}
