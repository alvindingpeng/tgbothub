package handlers

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/telegrambothub/backend/internal/database"
)

const wireGuardDumpPath = "/run/telegrambothub/wg0.dump"

type wireGuardPeer struct {
	NodeID          string `json:"node_id"`
	PublicKey       string `json:"public_key"`
	InternalIP      string `json:"internal_ip"`
	Endpoint        string `json:"endpoint"`
	AllowedIPs      string `json:"allowed_ips"`
	LatestHandshake string `json:"latest_handshake"`
	HandshakeSec    int64  `json:"handshake_sec"`
	TransferRX      int64  `json:"transfer_rx"`
	TransferTX      int64  `json:"transfer_tx"`
}

type wireGuardSnapshot struct {
	PublicKey string
	Port      int
	Peers     map[string]wireGuardPeer
}

func readWireGuardSnapshot(path string, now time.Time) (wireGuardSnapshot, error) {
	f, err := os.Open(path)
	if err != nil {
		return wireGuardSnapshot{}, err
	}
	defer f.Close()

	out := wireGuardSnapshot{Peers: map[string]wireGuardPeer{}}
	s := bufio.NewScanner(f)
	for line := 0; s.Scan(); line++ {
		fields := strings.Fields(s.Text())
		if line == 0 {
			if len(fields) < 3 {
				return wireGuardSnapshot{}, fmt.Errorf("invalid interface snapshot")
			}
			out.PublicKey = fields[1]
			out.Port, _ = strconv.Atoi(fields[2])
			continue
		}
		if len(fields) < 8 {
			continue
		}
		handshake, _ := strconv.ParseInt(fields[4], 10, 64)
		rx, _ := strconv.ParseInt(fields[5], 10, 64)
		tx, _ := strconv.ParseInt(fields[6], 10, 64)
		peer := wireGuardPeer{PublicKey: fields[0], Endpoint: fields[2], AllowedIPs: fields[3], TransferRX: rx, TransferTX: tx}
		if handshake > 0 {
			t := time.Unix(handshake, 0)
			peer.LatestHandshake = t.UTC().Format(time.RFC3339)
			peer.HandshakeSec = max(0, int64(now.Sub(t).Seconds()))
		} else {
			peer.LatestHandshake = "never"
		}
		out.Peers[peer.PublicKey] = peer
	}
	return out, s.Err()
}

func (h *NodeHandler) WireGuard(c *gin.Context) {
	snapshot, err := readWireGuardSnapshot(wireGuardDumpPath, time.Now())
	available := err == nil
	if err != nil {
		snapshot = wireGuardSnapshot{Peers: map[string]wireGuardPeer{}}
	}

	rows, queryErr := database.Pool.Query(context.Background(), `SELECT id,wg_public_key,wg_internal_ip,wg_endpoint FROM nodes WHERE wg_enabled=true AND id<>'local' ORDER BY order_index,created_at`)
	if queryErr != nil {
		Error(c, http.StatusInternalServerError, "query WireGuard peers failed")
		return
	}
	defer rows.Close()
	peers := make([]wireGuardPeer, 0)
	for rows.Next() {
		var id, key, ip, endpoint string
		if rows.Scan(&id, &key, &ip, &endpoint) != nil {
			continue
		}
		peer := snapshot.Peers[key]
		peer.NodeID, peer.PublicKey, peer.InternalIP = id, key, ip
		if peer.Endpoint == "" {
			peer.Endpoint = endpoint
		}
		if peer.AllowedIPs == "" && ip != "" {
			peer.AllowedIPs = ip + "/32"
		}
		if peer.LatestHandshake == "" {
			peer.LatestHandshake = "unknown"
		}
		peers = append(peers, peer)
	}

	port := snapshot.Port
	if port == 0 {
		port = 51820
	}
	c.JSON(http.StatusOK, gin.H{
		"enabled": true, "available": available, "interface": "wg0", "subnet": "10.66.0.0/24",
		"control_plane_ip": "10.66.0.1", "public_endpoint": os.Getenv("WIREGUARD_PUBLIC_ENDPOINT"),
		"public_key": snapshot.PublicKey, "port": port, "peers": peers,
	})
}

func (h *NodeHandler) NodeWireGuard(c *gin.Context) {
	var id, key, ip, endpoint string
	var enabled bool
	err := database.Pool.QueryRow(context.Background(), `SELECT id,wg_enabled,wg_public_key,wg_internal_ip,wg_endpoint FROM nodes WHERE id=$1`, c.Param("id")).Scan(&id, &enabled, &key, &ip, &endpoint)
	if err != nil {
		Error(c, http.StatusNotFound, "node not found")
		return
	}
	if !enabled || key == "" {
		c.JSON(http.StatusOK, gin.H{"config": nil, "status": nil})
		return
	}

	snapshot, _ := readWireGuardSnapshot(wireGuardDumpPath, time.Now())
	peer := snapshot.Peers[key]
	peer.NodeID, peer.PublicKey, peer.InternalIP = id, key, ip
	if peer.Endpoint == "" {
		peer.Endpoint = endpoint
	}
	if peer.AllowedIPs == "" {
		peer.AllowedIPs = ip + "/32"
	}
	if peer.LatestHandshake == "" {
		peer.LatestHandshake = "unknown"
	}
	port := snapshot.Port
	if port == 0 {
		port = 51820
	}
	publicEndpoint := os.Getenv("WIREGUARD_PUBLIC_ENDPOINT")
	config := fmt.Sprintf("[Interface]\nPrivateKey = <generate-and-keep-on-node>\nAddress = %s/32\n\n[Peer]\nPublicKey = %s\nEndpoint = %s\nAllowedIPs = 10.66.0.0/24\nPersistentKeepalive = 25\n", ip, snapshot.PublicKey, publicEndpoint)
	c.JSON(http.StatusOK, gin.H{"config": gin.H{
		"enabled": true, "node_ip": ip, "cp_public_key": snapshot.PublicKey, "cp_endpoint": publicEndpoint,
		"cp_port": port, "control_plane_ip": "10.66.0.1", "allowed_ips": "10.66.0.0/24", "config_text": config,
	}, "status": peer})
}
