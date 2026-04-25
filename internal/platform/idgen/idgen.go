package idgen

import "github.com/google/uuid"

// Generator 抽象 ID 生成策略，便于后续替换为雪花号等实现。
type Generator interface {
	NewString() string
}

// UUIDGenerator 使用 UUID 生成无状态字符串主键。
type UUIDGenerator struct{}

// NewUUIDGenerator 创建默认 UUID 生成器。
func NewUUIDGenerator() UUIDGenerator {
	return UUIDGenerator{}
}

// NewString 返回一个新的 UUID 字符串。
func (UUIDGenerator) NewString() string {
	return uuid.NewString()
}
