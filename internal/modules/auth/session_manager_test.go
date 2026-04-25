package auth

import (
	"testing"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/clock"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/platform/idgen"
)

// fixedClock 是一个返回固定时间的测试时钟。
type fixedClock struct {
	now time.Time
}

// Now 返回固定时间，供 session manager 测试做可预测断言。
func (c fixedClock) Now() time.Time {
	return c.now
}

// fixedGenerator 是一个按顺序吐出预置字符串的测试 ID 生成器。
type fixedGenerator struct {
	values []string
	index  int
}

// NewString 按预置顺序返回字符串，便于断言 token 拼接结果。
func (g *fixedGenerator) NewString() string {
	value := g.values[g.index]
	g.index++
	return value
}

// TestOpaqueSessionManagerNewSessionToken 验证 token、hash 与过期时间的生成规则。
func TestOpaqueSessionManagerNewSessionToken(t *testing.T) {
	generator := &fixedGenerator{values: []string{"alpha", "beta"}}
	now := time.Date(2026, 3, 26, 12, 0, 0, 0, time.UTC)
	manager := NewOpaqueSessionManager(generator, fixedClock{now: now}, 2*time.Hour)

	plain, hash, expiresAt, err := manager.NewSessionToken()
	if err != nil {
		t.Fatalf("NewSessionToken 返回错误: %v", err)
	}
	if plain != "alphabeta" {
		t.Fatalf("plain token 不符合预期: %q", plain)
	}
	if hash != manager.HashToken(plain) {
		t.Fatal("返回的 hash 应等于对 plain token 重新计算的结果")
	}
	if !expiresAt.Equal(now.Add(2 * time.Hour)) {
		t.Fatalf("过期时间不符合预期: got %v want %v", expiresAt, now.Add(2*time.Hour))
	}
}

// 这里显式断言 fixedClock 满足 clock.Clock，避免后续测试替身接口漂移。
var _ clock.Clock = fixedClock{}

// 这里显式断言 fixedGenerator 满足 idgen.Generator，避免后续测试替身接口漂移。
var _ idgen.Generator = (*fixedGenerator)(nil)
