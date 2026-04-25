package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/clock"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/idgen"
)

// OpaqueSessionManager 生成不透明 token，并仅把其哈希值落库。
type OpaqueSessionManager struct {
	idgen idgen.Generator
	clock clock.Clock
	ttl   time.Duration
}

// NewOpaqueSessionManager 创建默认 session token 管理器。
func NewOpaqueSessionManager(idgen idgen.Generator, clock clock.Clock, ttl time.Duration) OpaqueSessionManager {
	return OpaqueSessionManager{idgen: idgen, clock: clock, ttl: ttl}
}

// NewSessionToken 返回原始 token、哈希值和过期时间，供 service 同时下发与持久化。
func (m OpaqueSessionManager) NewSessionToken() (plain string, hash string, expiresAt time.Time, err error) {
	plain = m.idgen.NewString() + m.idgen.NewString()
	hash = m.HashToken(plain)
	expiresAt = m.clock.Now().Add(m.ttl)
	return plain, hash, expiresAt, nil
}

// HashToken 使用 SHA-256 计算 token 摘要，避免原始 token 入库。
func (m OpaqueSessionManager) HashToken(token string) string {
	digest := sha256.Sum256([]byte(token))
	return hex.EncodeToString(digest[:])
}
