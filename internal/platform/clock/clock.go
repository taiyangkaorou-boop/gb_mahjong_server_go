package clock

import "time"

// Clock 抽象当前时间来源，方便测试里替换为可控时钟。
type Clock interface {
	Now() time.Time
}

// SystemClock 使用真实系统时间，并统一返回 UTC。
type SystemClock struct{}

// NewSystemClock 创建默认系统时钟实现。
func NewSystemClock() SystemClock {
	return SystemClock{}
}

// Now 返回当前 UTC 时间，避免跨时区比较出错。
func (SystemClock) Now() time.Time {
	return time.Now().UTC()
}
