package auth

import "time"

// UserStatus 表示账号当前生命周期状态。
type UserStatus string

// UserStatusActive 表示账号可正常登录和参与业务流程。
const UserStatusActive UserStatus = "ACTIVE"

// SessionStatus 表示登录 session 当前所处状态。
type SessionStatus string

// const 块集中定义登录 session 的生命周期状态。
const (
	// SessionStatusActive 表示 session 仍可用于鉴权。
	SessionStatusActive SessionStatus = "ACTIVE"
	// SessionStatusRevoked 表示 session 已被主动登出或撤销。
	SessionStatusRevoked SessionStatus = "REVOKED"
	// SessionStatusExpired 表示 session 已过期，不再允许继续使用。
	SessionStatusExpired SessionStatus = "EXPIRED"
)

// User 是 auth 模块内部使用的用户领域模型。
type User struct {
	ID           int64
	Username     string
	PasswordHash string
	Status       UserStatus
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Session 是持久化登录态对应的领域模型。
type Session struct {
	ID         int64
	UserID     int64
	TokenHash  string
	Status     SessionStatus
	ClientIP   string
	UserAgent  string
	ExpiredAt  time.Time
	LastSeenAt *time.Time
	CreatedAt  time.Time
	RevokedAt  *time.Time
}

// RegisterInput 是注册流程的输入对象。
type RegisterInput struct {
	Username string
	Password string
}

// LoginInput 是登录流程的输入对象，并携带设备上下文信息。
type LoginInput struct {
	Username  string
	Password  string
	ClientIP  string
	UserAgent string
}

// LoginResult 汇总登录成功后需要返回给传输层的数据。
type LoginResult struct {
	User         User
	SessionToken string
	ExpiresAt    time.Time
}

// SessionPrincipal 是连接或请求上下文里缓存的已鉴权主体信息。
type SessionPrincipal struct {
	UserID       int64
	Username     string
	SessionToken string
	ExpiresAt    time.Time
}
