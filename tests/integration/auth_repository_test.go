package integration_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/infra/postgres"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/tests/testkit"
)

// TestAuthRepositoriesAndMigrations 验证 auth 仓储和 0001 migration 的闭环可用性。
func TestAuthRepositoriesAndMigrations(t *testing.T) {
	pg := testkit.StartPostgres(t)
	db := pg.OpenDB(t)
	testkit.ApplyAuthSchemaUp(t, db)

	if !testkit.TableExists(t, db, "users") || !testkit.TableExists(t, db, "user_sessions") {
		t.Fatal("auth migration 执行后应创建 users 和 user_sessions 表")
	}

	ctx := context.Background()
	userRepo := postgres.NewUserRepository(db)
	sessionRepo := postgres.NewSessionRepository(db)
	now := time.Now().UTC().Truncate(time.Second)

	createdUser, err := userRepo.Create(ctx, auth.User{
		Username:     "repo-alice",
		PasswordHash: "hash:secret123",
		Status:       auth.UserStatusActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	if createdUser.ID == 0 {
		t.Fatal("创建用户后应返回数据库主键")
	}

	byUsername, err := userRepo.GetByUsername(ctx, "repo-alice")
	if err != nil {
		t.Fatalf("按用户名读取用户失败: %v", err)
	}
	if byUsername.ID != createdUser.ID {
		t.Fatalf("按用户名读取的用户不一致: got %d want %d", byUsername.ID, createdUser.ID)
	}

	byID, err := userRepo.GetByID(ctx, createdUser.ID)
	if err != nil {
		t.Fatalf("按 ID 读取用户失败: %v", err)
	}
	if byID.Username != "repo-alice" {
		t.Fatalf("按 ID 读取的用户名不符合预期: %q", byID.Username)
	}

	createdSession, err := sessionRepo.Create(ctx, auth.Session{
		UserID:    createdUser.ID,
		TokenHash: "repo-token-hash",
		Status:    auth.SessionStatusActive,
		ClientIP:  "127.0.0.1",
		UserAgent: "repo-test",
		ExpiredAt: now.Add(2 * time.Hour),
		CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("创建 session 失败: %v", err)
	}
	if createdSession.ID == 0 {
		t.Fatal("创建 session 后应返回数据库主键")
	}

	activeSession, err := sessionRepo.GetActiveByTokenHash(ctx, "repo-token-hash")
	if err != nil {
		t.Fatalf("按 token_hash 读取活跃 session 失败: %v", err)
	}
	if activeSession.UserID != createdUser.ID {
		t.Fatalf("session 归属用户不正确: got %d want %d", activeSession.UserID, createdUser.ID)
	}

	lastSeen := now.Add(15 * time.Minute)
	if err := sessionRepo.UpdateLastSeen(ctx, "repo-token-hash", lastSeen); err != nil {
		t.Fatalf("更新 last_seen 失败: %v", err)
	}
	reloadedAfterSeen, err := sessionRepo.GetActiveByTokenHash(ctx, "repo-token-hash")
	if err != nil {
		t.Fatalf("更新 last_seen 后重新读取 session 失败: %v", err)
	}
	if reloadedAfterSeen.LastSeenAt == nil || !reloadedAfterSeen.LastSeenAt.Equal(lastSeen) {
		t.Fatalf("last_seen 未正确落库: %+v", reloadedAfterSeen.LastSeenAt)
	}

	if err := sessionRepo.ExpireByTokenHash(ctx, "repo-token-hash"); err != nil {
		t.Fatalf("标记 session 过期失败: %v", err)
	}
	if _, err := sessionRepo.GetActiveByTokenHash(ctx, "repo-token-hash"); err == nil {
		t.Fatal("标记为 EXPIRED 后不应再读到活跃 session")
	}

	secondSession, err := sessionRepo.Create(ctx, auth.Session{
		UserID:    createdUser.ID,
		TokenHash: "repo-token-hash-2",
		Status:    auth.SessionStatusActive,
		ClientIP:  "127.0.0.1",
		UserAgent: "repo-test",
		ExpiredAt: now.Add(3 * time.Hour),
		CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("创建第二条 session 失败: %v", err)
	}
	if secondSession.ID == 0 {
		t.Fatal("第二条 session 应返回数据库主键")
	}

	revokedAt := now.Add(30 * time.Minute)
	if err := sessionRepo.RevokeByTokenHash(ctx, "repo-token-hash-2", revokedAt); err != nil {
		t.Fatalf("撤销 session 失败: %v", err)
	}
	if _, err := sessionRepo.GetActiveByTokenHash(ctx, "repo-token-hash-2"); err == nil {
		t.Fatal("撤销后的 session 不应再被当成活跃 session 读取")
	}

	assertSessionStatus(t, db, "repo-token-hash", auth.SessionStatusExpired)
	assertSessionStatus(t, db, "repo-token-hash-2", auth.SessionStatusRevoked)

	testkit.ApplyAuthSchemaDown(t, db)
	if testkit.TableExists(t, db, "users") || testkit.TableExists(t, db, "user_sessions") {
		t.Fatal("down migration 执行后不应保留 auth 表")
	}
}

// assertSessionStatus 直接查询数据库，确认 session 状态已经按预期持久化。
func assertSessionStatus(t *testing.T, db *sql.DB, tokenHash string, want auth.SessionStatus) {
	t.Helper()
	var status string
	if err := db.QueryRowContext(context.Background(), `SELECT status FROM user_sessions WHERE token_hash = $1`, tokenHash).Scan(&status); err != nil {
		t.Fatalf("查询 session 状态失败: %v", err)
	}
	if status != string(want) {
		t.Fatalf("session 状态不符合预期: got %s want %s", status, want)
	}
}
