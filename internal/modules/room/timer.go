package room

import "time"

// stopTimer 安全停止旧定时器，避免旧窗口超时串入新状态。
func stopTimer(timer *time.Timer) {
	if timer == nil {
		return
	}
	timer.Stop()
}
