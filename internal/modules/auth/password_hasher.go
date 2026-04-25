package auth

import "golang.org/x/crypto/bcrypt"

// BcryptPasswordHasher 使用 bcrypt 实现密码哈希与校验。
type BcryptPasswordHasher struct{}

// NewBcryptPasswordHasher 创建默认密码哈希器。
func NewBcryptPasswordHasher() BcryptPasswordHasher {
	return BcryptPasswordHasher{}
}

// Hash 把明文密码转换为 bcrypt 哈希串。
func (BcryptPasswordHasher) Hash(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// Compare 校验明文密码是否与已保存哈希匹配。
func (BcryptPasswordHasher) Compare(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}
