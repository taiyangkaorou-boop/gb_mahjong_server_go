package auth

import "testing"

// TestBcryptPasswordHasherHashAndCompare 验证密码哈希与校验的基本正确性。
func TestBcryptPasswordHasherHashAndCompare(t *testing.T) {
	hasher := NewBcryptPasswordHasher()
	hash, err := hasher.Hash("secret-123")
	if err != nil {
		t.Fatalf("Hash 返回错误: %v", err)
	}
	if hash == "" {
		t.Fatal("Hash 返回空字符串")
	}
	if hash == "secret-123" {
		t.Fatal("Hash 不应直接等于明文密码")
	}
	if err := hasher.Compare(hash, "secret-123"); err != nil {
		t.Fatalf("Compare 应该通过: %v", err)
	}
	if err := hasher.Compare(hash, "wrong-password"); err == nil {
		t.Fatal("Compare 对错误密码应返回失败")
	}
}
