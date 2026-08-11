package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"
	"time"
)

func TestValidStripeSignature(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	body := []byte(`{"id":"evt_1"}`)
	secret := "whsec_test"
	stamp := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(stamp + "."))
	mac.Write(body)
	header := "t=" + stamp + ",v1=" + hex.EncodeToString(mac.Sum(nil))
	if !validStripeSignature(body, secret, header, now) {
		t.Fatal("valid signature rejected")
	}
	if validStripeSignature([]byte(`{"id":"tampered"}`), secret, header, now) {
		t.Fatal("tampered payload accepted")
	}
	if validStripeSignature(body, secret, header, now.Add(6*time.Minute)) {
		t.Fatal("stale signature accepted")
	}
}
