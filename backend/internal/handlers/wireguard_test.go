package handlers

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadWireGuardSnapshotHidesPrivateKeyAndParsesPeers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wg0.dump")
	dump := "(hidden) control-public-key 51820 off\nnode-public-key (none) 203.0.113.5:51820 10.66.0.3/32 100 2048 4096 25\n"
	if err := os.WriteFile(path, []byte(dump), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := readWireGuardSnapshot(path, time.Unix(130, 0))
	if err != nil {
		t.Fatal(err)
	}
	if s.PublicKey != "control-public-key" || s.Port != 51820 {
		t.Fatalf("unexpected interface: %#v", s)
	}
	p := s.Peers["node-public-key"]
	if p.HandshakeSec != 30 || p.TransferRX != 2048 || p.TransferTX != 4096 {
		t.Fatalf("unexpected peer: %#v", p)
	}
}
