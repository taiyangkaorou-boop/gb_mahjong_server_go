package auth

import (
	"context"
	"time"
)

// UserRepository 定义用户持久化所需的最小仓储接口。
type UserRepository interface {
	Create(ctx context.Context, user User) (User, error)
	GetByUsername(ctx context.Context, username string) (User, error)
	GetByID(ctx context.Context, id int64) (User, error)
}

// SessionRepository 定义 session 持久化与撤销所需的仓储接口。
type SessionRepository interface {
	Create(ctx context.Context, session Session) (Session, error)
	GetActiveByTokenHash(ctx context.Context, tokenHash string) (Session, error)
	UpdateLastSeen(ctx context.Context, tokenHash string, at time.Time) error
	ExpireByTokenHash(ctx context.Context, tokenHash string) error
	RevokeByTokenHash(ctx context.Context, tokenHash string, revokedAt time.Time) error
}

// PasswordHasher 抽象密码哈希算法，便于测试替身和后续升级。
type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) error
}

// SessionManager 抽象 token 生成与哈希策略，避免 service 感知具体实现细节。
type SessionManager interface {
	NewSessionToken() (plain string, hash string, expiresAt time.Time, err error)
	HashToken(token string) string
}
