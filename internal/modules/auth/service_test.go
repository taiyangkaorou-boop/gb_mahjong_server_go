package auth

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

// fakeUserRepo 是 auth.UserRepository 的内存测试替身。
type fakeUserRepo struct {
	byUsername map[string]User
	byID       map[int64]User
	nextID     int64
	createErr  error
	getByIDErr error
}

// newFakeUserRepo 创建一个内存版用户仓储，供 service 单测复用。
func newFakeUserRepo() *fakeUserRepo {
	return &fakeUserRepo{
		byUsername: make(map[string]User),
		byID:       make(map[int64]User),
		nextID:     1,
	}
}

// Create 把用户写入内存仓储，并模拟数据库主键自增。
func (r *fakeUserRepo) Create(_ context.Context, user User) (User, error) {
	if r.createErr != nil {
		return User{}, r.createErr
	}
	if _, exists := r.byUsername[user.Username]; exists {
		return User{}, ErrUsernameTaken
	}
	user.ID = r.nextID
	r.nextID++
	r.byUsername[user.Username] = user
	r.byID[user.ID] = user
	return user, nil
}

// GetByUsername 按用户名读取内存中的用户记录。
func (r *fakeUserRepo) GetByUsername(_ context.Context, username string) (User, error) {
	user, ok := r.byUsername[username]
	if !ok {
		return User{}, sql.ErrNoRows
	}
	return user, nil
}

// GetByID 按主键读取内存中的用户记录。
func (r *fakeUserRepo) GetByID(_ context.Context, id int64) (User, error) {
	if r.getByIDErr != nil {
		return User{}, r.getByIDErr
	}
	user, ok := r.byID[id]
	if !ok {
		return User{}, sql.ErrNoRows
	}
	return user, nil
}

// fakeSessionRepo 是 auth.SessionRepository 的内存测试替身。
type fakeSessionRepo struct {
	byHash         map[string]Session
	createErr      error
	updateErr      error
	expireErr      error
	revokeErr      error
	expiredHashes  []string
	revokedHashes  []string
	updatedHashes  []string
	lastSeenValues []time.Time
}

// newFakeSessionRepo 创建一个内存版 session 仓储，供 service 单测复用。
func newFakeSessionRepo() *fakeSessionRepo {
	return &fakeSessionRepo{byHash: make(map[string]Session)}
}

// Create 把 session 写入内存仓储，并模拟数据库主键自增。
func (r *fakeSessionRepo) Create(_ context.Context, session Session) (Session, error) {
	if r.createErr != nil {
		return Session{}, r.createErr
	}
	session.ID = int64(len(r.byHash) + 1)
	r.byHash[session.TokenHash] = session
	return session, nil
}

// GetActiveByTokenHash 返回当前仍处于 ACTIVE 的 session。
func (r *fakeSessionRepo) GetActiveByTokenHash(_ context.Context, tokenHash string) (Session, error) {
	session, ok := r.byHash[tokenHash]
	if !ok || session.Status != SessionStatusActive {
		return Session{}, sql.ErrNoRows
	}
	return session, nil
}

// UpdateLastSeen 模拟把最近活跃时间写回持久层。
func (r *fakeSessionRepo) UpdateLastSeen(_ context.Context, tokenHash string, at time.Time) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	session, ok := r.byHash[tokenHash]
	if !ok {
		return sql.ErrNoRows
	}
	session.LastSeenAt = &at
	r.byHash[tokenHash] = session
	r.updatedHashes = append(r.updatedHashes, tokenHash)
	r.lastSeenValues = append(r.lastSeenValues, at)
	return nil
}

// ExpireByTokenHash 模拟把活跃 session 收敛为 EXPIRED。
func (r *fakeSessionRepo) ExpireByTokenHash(_ context.Context, tokenHash string) error {
	if r.expireErr != nil {
		return r.expireErr
	}
	session, ok := r.byHash[tokenHash]
	if !ok {
		return sql.ErrNoRows
	}
	session.Status = SessionStatusExpired
	r.byHash[tokenHash] = session
	r.expiredHashes = append(r.expiredHashes, tokenHash)
	return nil
}

// RevokeByTokenHash 模拟把活跃 session 撤销为 REVOKED。
func (r *fakeSessionRepo) RevokeByTokenHash(_ context.Context, tokenHash string, revokedAt time.Time) error {
	if r.revokeErr != nil {
		return r.revokeErr
	}
	session, ok := r.byHash[tokenHash]
	if !ok {
		return sql.ErrNoRows
	}
	session.Status = SessionStatusRevoked
	session.RevokedAt = &revokedAt
	r.byHash[tokenHash] = session
	r.revokedHashes = append(r.revokedHashes, tokenHash)
	return nil
}

// fakeHasher 是 PasswordHasher 的极简测试替身。
type fakeHasher struct{}

// Hash 使用固定前缀构造可预测的测试哈希值。
func (fakeHasher) Hash(password string) (string, error) {
	return "hash:" + password, nil
}

// Compare 按固定前缀规则校验密码是否匹配。
func (fakeHasher) Compare(hash, password string) error {
	if hash != "hash:"+password {
		return errors.New("password mismatch")
	}
	return nil
}

// fakeSessionManager 是 SessionManager 的极简测试替身。
type fakeSessionManager struct {
	plain     string
	hash      string
	expiresAt time.Time
}

// NewSessionToken 返回预置的 token、hash 和过期时间。
func (m fakeSessionManager) NewSessionToken() (string, string, time.Time, error) {
	return m.plain, m.hash, m.expiresAt, nil
}

// HashToken 对测试里关心的 token 返回可预测哈希值。
func (m fakeSessionManager) HashToken(token string) string {
	if token == m.plain {
		return m.hash
	}
	return "hash:" + token
}

// newServiceForTest 统一装配 service 单测所需的 fake 依赖。
func newServiceForTest(now time.Time) (*Service, *fakeUserRepo, *fakeSessionRepo, fakeSessionManager) {
	users := newFakeUserRepo()
	sessions := newFakeSessionRepo()
	manager := fakeSessionManager{
		plain:     "plain-token",
		hash:      "hashed-token",
		expiresAt: now.Add(2 * time.Hour),
	}
	service := NewService(users, sessions, fakeHasher{}, manager, fixedClock{now: now})
	return service, users, sessions, manager
}

// TestServiceRegisterSuccess 验证注册流程会创建用户并保存密码哈希。
func TestServiceRegisterSuccess(t *testing.T) {
	now := time.Date(2026, 3, 26, 12, 0, 0, 0, time.UTC)
	service, users, _, _ := newServiceForTest(now)

	user, err := service.Register(context.Background(), RegisterInput{Username: "alice", Password: "secret123"})
	if err != nil {
		t.Fatalf("Register 返回错误: %v", err)
	}
	if user.ID == 0 {
		t.Fatal("注册后用户 ID 不应为 0")
	}
	if got := users.byUsername["alice"].PasswordHash; got != "hash:secret123" {
		t.Fatalf("密码哈希不符合预期: %q", got)
	}
}

// TestServiceRegisterDuplicateUsername 验证重复用户名会被拒绝。
func TestServiceRegisterDuplicateUsername(t *testing.T) {
	now := time.Date(2026, 3, 26, 12, 0, 0, 0, time.UTC)
	service, users, _, _ := newServiceForTest(now)
	users.byUsername["alice"] = User{ID: 1, Username: "alice"}

	_, err := service.Register(context.Background(), RegisterInput{Username: "alice", Password: "secret123"})
	if !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("预期 ErrUsernameTaken，实际得到: %v", err)
	}
}

// TestServiceLoginSuccess 验证登录会创建活跃 session 并返回 token。
func TestServiceLoginSuccess(t *testing.T) {
	now := time.Date(2026, 3, 26, 12, 0, 0, 0, time.UTC)
	service, users, sessions, manager := newServiceForTest(now)
	users.byUsername["alice"] = User{ID: 1, Username: "alice", PasswordHash: "hash:secret123", Status: UserStatusActive}
	users.byID[1] = users.byUsername["alice"]

	result, err := service.Login(context.Background(), LoginInput{Username: "alice", Password: "secret123", ClientIP: "127.0.0.1", UserAgent: "go-test"})
	if err != nil {
		t.Fatalf("Login 返回错误: %v", err)
	}
	if result.SessionToken != manager.plain {
		t.Fatalf("session token 不符合预期: %q", result.SessionToken)
	}
	session, ok := sessions.byHash[manager.hash]
	if !ok {
		t.Fatal("登录后应创建 session 记录")
	}
	if session.ClientIP != "127.0.0.1" || session.UserAgent != "go-test" {
		t.Fatalf("session 审计字段不符合预期: %+v", session)
	}
}

// TestServiceLoginInvalidPassword 验证错误密码不会创建 session。
func TestServiceLoginInvalidPassword(t *testing.T) {
	now := time.Date(2026, 3, 26, 12, 0, 0, 0, time.UTC)
	service, users, sessions, _ := newServiceForTest(now)
	users.byUsername["alice"] = User{ID: 1, Username: "alice", PasswordHash: "hash:secret123", Status: UserStatusActive}

	_, err := service.Login(context.Background(), LoginInput{Username: "alice", Password: "wrong"})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("预期 ErrInvalidCredentials，实际得到: %v", err)
	}
	if len(sessions.byHash) != 0 {
		t.Fatal("错误密码不应创建 session")
	}
}

// TestServiceAuthenticateSessionSuccess 验证 session 鉴权成功时会刷新 last_seen。
func TestServiceAuthenticateSessionSuccess(t *testing.T) {
	now := time.Date(2026, 3, 26, 12, 0, 0, 0, time.UTC)
	service, users, sessions, manager := newServiceForTest(now)
	users.byID[1] = User{ID: 1, Username: "alice", Status: UserStatusActive}
	sessions.byHash[manager.hash] = Session{UserID: 1, TokenHash: manager.hash, Status: SessionStatusActive, ExpiredAt: manager.expiresAt}

	principal, err := service.AuthenticateSession(context.Background(), manager.plain)
	if err != nil {
		t.Fatalf("AuthenticateSession 返回错误: %v", err)
	}
	if principal.UserID != 1 || principal.Username != "alice" {
		t.Fatalf("鉴权主体不符合预期: %+v", principal)
	}
	if len(sessions.updatedHashes) != 1 || sessions.updatedHashes[0] != manager.hash {
		t.Fatalf("应刷新 last_seen，实际记录: %+v", sessions.updatedHashes)
	}
}

// TestServiceAuthenticateSessionExpired 验证过期 session 会被标记为 EXPIRED。
func TestServiceAuthenticateSessionExpired(t *testing.T) {
	now := time.Date(2026, 3, 26, 12, 0, 0, 0, time.UTC)
	service, _, sessions, manager := newServiceForTest(now)
	sessions.byHash[manager.hash] = Session{UserID: 1, TokenHash: manager.hash, Status: SessionStatusActive, ExpiredAt: now.Add(-time.Minute)}

	_, err := service.AuthenticateSession(context.Background(), manager.plain)
	if !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("预期 ErrSessionExpired，实际得到: %v", err)
	}
	if len(sessions.expiredHashes) != 1 || sessions.expiredHashes[0] != manager.hash {
		t.Fatalf("应记录过期 session，实际记录: %+v", sessions.expiredHashes)
	}
	if sessions.byHash[manager.hash].Status != SessionStatusExpired {
		t.Fatalf("session 状态应更新为 EXPIRED，实际为: %s", sessions.byHash[manager.hash].Status)
	}
}

// TestServiceLogoutRevokesSession 验证登出会撤销当前活跃 session。
func TestServiceLogoutRevokesSession(t *testing.T) {
	now := time.Date(2026, 3, 26, 12, 0, 0, 0, time.UTC)
	service, _, sessions, manager := newServiceForTest(now)
	sessions.byHash[manager.hash] = Session{UserID: 1, TokenHash: manager.hash, Status: SessionStatusActive, ExpiredAt: manager.expiresAt}

	if err := service.Logout(context.Background(), manager.plain); err != nil {
		t.Fatalf("Logout 返回错误: %v", err)
	}
	if len(sessions.revokedHashes) != 1 || sessions.revokedHashes[0] != manager.hash {
		t.Fatalf("应撤销对应 session，实际记录: %+v", sessions.revokedHashes)
	}
	if sessions.byHash[manager.hash].Status != SessionStatusRevoked {
		t.Fatalf("session 状态应更新为 REVOKED，实际为: %s", sessions.byHash[manager.hash].Status)
	}
}
