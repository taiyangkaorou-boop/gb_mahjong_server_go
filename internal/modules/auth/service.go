package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/clock"
)

// var 块集中定义 auth 模块会返回给上层的稳定领域错误。
var (
	// ErrUnauthorized 表示当前请求缺少合法登录态。
	ErrUnauthorized = errors.New("unauthorized")
	// ErrInvalidCredentials 表示用户名或密码校验失败。
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrUsernameTaken 表示注册时用户名已存在。
	ErrUsernameTaken = errors.New("username already exists")
	// ErrInvalidInput 表示请求参数不满足最小校验规则。
	ErrInvalidInput = errors.New("invalid input")
	// ErrSessionExpired 表示 session 已超过允许使用时间。
	ErrSessionExpired = errors.New("session expired")
)

// Service 封装注册、登录、鉴权和登出四条基础认证流程。
type Service struct {
	users    UserRepository
	sessions SessionRepository
	hasher   PasswordHasher
	manager  SessionManager
	clock    clock.Clock
}

// NewService 组装 auth 模块运行所需的全部依赖。
func NewService(
	users UserRepository,
	sessions SessionRepository,
	hasher PasswordHasher,
	manager SessionManager,
	clock clock.Clock,
) *Service {
	return &Service{
		users:    users,
		sessions: sessions,
		hasher:   hasher,
		manager:  manager,
		clock:    clock,
	}
}

// Register 创建新账号，并在创建前完成用户名唯一性与密码长度校验。
func (s *Service) Register(ctx context.Context, input RegisterInput) (User, error) {
	username := strings.TrimSpace(input.Username)
	if username == "" || len(input.Password) < 6 {
		return User{}, ErrInvalidInput
	}

	_, err := s.users.GetByUsername(ctx, username)
	if err == nil {
		return User{}, ErrUsernameTaken
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return User{}, fmt.Errorf("get user by username: %w", err)
	}

	hash, err := s.hasher.Hash(input.Password)
	if err != nil {
		return User{}, fmt.Errorf("hash password: %w", err)
	}

	now := s.clock.Now()
	user := User{
		Username:     username,
		PasswordHash: hash,
		Status:       UserStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	created, err := s.users.Create(ctx, user)
	if err != nil {
		if errors.Is(err, ErrUsernameTaken) {
			return User{}, ErrUsernameTaken
		}
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return created, nil
}

// Login 校验用户名密码，生成新的 session，并把其哈希值持久化。
func (s *Service) Login(ctx context.Context, input LoginInput) (LoginResult, error) {
	user, err := s.users.GetByUsername(ctx, strings.TrimSpace(input.Username))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return LoginResult{}, ErrInvalidCredentials
		}
		return LoginResult{}, fmt.Errorf("get user by username: %w", err)
	}

	if err := s.hasher.Compare(user.PasswordHash, input.Password); err != nil {
		return LoginResult{}, ErrInvalidCredentials
	}

	plain, hash, expiresAt, err := s.manager.NewSessionToken()
	if err != nil {
		return LoginResult{}, fmt.Errorf("new session token: %w", err)
	}

	now := s.clock.Now()
	_, err = s.sessions.Create(ctx, Session{
		UserID:    user.ID,
		TokenHash: hash,
		Status:    SessionStatusActive,
		ClientIP:  input.ClientIP,
		UserAgent: input.UserAgent,
		ExpiredAt: expiresAt,
		CreatedAt: now,
	})
	if err != nil {
		return LoginResult{}, fmt.Errorf("create session: %w", err)
	}

	return LoginResult{User: user, SessionToken: plain, ExpiresAt: expiresAt}, nil
}

// AuthenticateSession 校验 token、拉取用户身份并刷新最近活跃时间。
func (s *Service) AuthenticateSession(ctx context.Context, token string) (SessionPrincipal, error) {
	if strings.TrimSpace(token) == "" {
		return SessionPrincipal{}, ErrUnauthorized
	}

	hash := s.manager.HashToken(token)
	session, err := s.sessions.GetActiveByTokenHash(ctx, hash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SessionPrincipal{}, ErrUnauthorized
		}
		return SessionPrincipal{}, fmt.Errorf("get session by token hash: %w", err)
	}

	now := s.clock.Now()
	if !session.ExpiredAt.After(now) {
		if err := s.sessions.ExpireByTokenHash(ctx, hash); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return SessionPrincipal{}, fmt.Errorf("expire session: %w", err)
		}
		return SessionPrincipal{}, ErrSessionExpired
	}

	user, err := s.users.GetByID(ctx, session.UserID)
	if err != nil {
		return SessionPrincipal{}, fmt.Errorf("get user by id: %w", err)
	}

	if err := s.sessions.UpdateLastSeen(ctx, hash, now); err != nil {
		return SessionPrincipal{}, fmt.Errorf("update last seen: %w", err)
	}

	return SessionPrincipal{
		UserID:       user.ID,
		Username:     user.Username,
		SessionToken: token,
		ExpiresAt:    session.ExpiredAt,
	}, nil
}

// Logout 撤销给定 token 对应的活跃 session。
func (s *Service) Logout(ctx context.Context, token string) error {
	if strings.TrimSpace(token) == "" {
		return ErrUnauthorized
	}
	hash := s.manager.HashToken(token)
	if err := s.sessions.RevokeByTokenHash(ctx, hash, s.clock.Now()); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUnauthorized
		}
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}
