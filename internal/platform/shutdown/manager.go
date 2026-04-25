package shutdown

import (
	"context"
	"time"
)

// Hook 表示一个可在服务退出时执行的清理函数。
type Hook func(context.Context) error

// Manager 负责以固定顺序执行资源释放逻辑。
type Manager struct {
	timeout time.Duration
	hooks   []Hook
}

// New 创建一个带统一超时时间的关闭管理器。
func New(timeout time.Duration) *Manager {
	return &Manager{timeout: timeout}
}

// Add 追加关闭钩子，后注册的资源会先关闭。
func (m *Manager) Add(hooks ...Hook) {
	m.hooks = append(m.hooks, hooks...)
}

// CloseAll 在统一超时上下文内按逆序执行全部关闭钩子。
func (m *Manager) CloseAll(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, m.timeout)
	defer cancel()

	var firstErr error
	for i := len(m.hooks) - 1; i >= 0; i-- {
		if err := m.hooks[i](ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
