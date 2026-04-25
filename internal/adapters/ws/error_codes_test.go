package ws

import (
	"errors"
	"testing"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
)

// TestMapError 验证领域错误到协议错误码的映射保持稳定。
func TestMapError(t *testing.T) {
	// 这里用表驱动测试固定协议层错误码映射，避免后续 handler 修改时漂移。
	tests := []struct {
		name string
		err  error
		want pb.ErrorCode
	}{
		{name: "bad request", err: auth.ErrInvalidInput, want: pb.ErrorCode_ERROR_CODE_BAD_REQUEST},
		{name: "unauthorized", err: auth.ErrUnauthorized, want: pb.ErrorCode_ERROR_CODE_UNAUTHORIZED},
		{name: "invalid credentials", err: auth.ErrInvalidCredentials, want: pb.ErrorCode_ERROR_CODE_UNAUTHORIZED},
		{name: "conflict", err: auth.ErrUsernameTaken, want: pb.ErrorCode_ERROR_CODE_CONFLICT},
		{name: "session expired", err: auth.ErrSessionExpired, want: pb.ErrorCode_ERROR_CODE_SESSION_EXPIRED},
		{name: "internal", err: errors.New("boom"), want: pb.ErrorCode_ERROR_CODE_INTERNAL},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mapError(tc.err)
			if got == nil {
				t.Fatal("mapError returned nil")
			}
			if got.Code != tc.want {
				t.Fatalf("unexpected code: got %v want %v", got.Code, tc.want)
			}
		})
	}
}
