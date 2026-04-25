package httpx

import "net/http"

// NewHealthHandler 返回最小健康检查处理器，供进程存活探测使用。
func NewHealthHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}
