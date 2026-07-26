package middleware

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
)

var encryptionKey []byte

// InitEncryption 初始化加密密钥
func InitEncryption(key string) {
	// 确保密钥为 32 字节
	if len(key) >= 32 {
		encryptionKey = []byte(key[:32])
	} else {
		// 不足 32 字节则填充
		padded := make([]byte, 32)
		copy(padded, key)
		encryptionKey = padded
	}
}

// EncryptToken AES-256-GCM 加密
func EncryptToken(plaintext string) (string, error) {
	if len(encryptionKey) == 0 {
		return "", errors.New("加密密钥未初始化")
	}

	block, err := aes.NewCipher(encryptionKey)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return hex.EncodeToString(ciphertext), nil
}

// DecryptToken AES-256-GCM 解密
func DecryptToken(encHex string) (string, error) {
	if len(encryptionKey) == 0 {
		return "", errors.New("加密密钥未初始化")
	}

	ciphertext, err := hex.DecodeString(encHex)
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(encryptionKey)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", errors.New("密文太短")
	}

	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}

	return string(plaintext), nil
}
