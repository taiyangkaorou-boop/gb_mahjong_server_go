package ws

import (
	"testing"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
)

// TestIsUnauthenticatedAllowed 固定未鉴权连接允许发送的消息白名单。
func TestIsUnauthenticatedAllowed(t *testing.T) {
	// 这里固定未鉴权连接的允许消息集合，避免后续扩展时意外放开危险请求。
	tests := []struct {
		name string
		env  *pb.ClientEnvelope
		want bool
	}{
		{
			name: "register allowed",
			env:  &pb.ClientEnvelope{Payload: &pb.ClientEnvelope_RegisterRequest{RegisterRequest: &pb.RegisterRequest{}}},
			want: true,
		},
		{
			name: "login allowed",
			env:  &pb.ClientEnvelope{Payload: &pb.ClientEnvelope_LoginRequest{LoginRequest: &pb.LoginRequest{}}},
			want: true,
		},
		{
			name: "authenticate session allowed",
			env:  &pb.ClientEnvelope{Payload: &pb.ClientEnvelope_AuthenticateSessionRequest{AuthenticateSessionRequest: &pb.AuthenticateSessionRequest{}}},
			want: true,
		},
		{
			name: "list rooms blocked before auth",
			env:  &pb.ClientEnvelope{Payload: &pb.ClientEnvelope_ListRoomsRequest{ListRoomsRequest: &pb.ListRoomsRequest{}}},
			want: false,
		},
		{
			name: "create room blocked before auth",
			env:  &pb.ClientEnvelope{Payload: &pb.ClientEnvelope_CreateRoomRequest{CreateRoomRequest: &pb.CreateRoomRequest{}}},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isUnauthenticatedAllowed(tc.env); got != tc.want {
				t.Fatalf("unexpected allow result: got %v want %v", got, tc.want)
			}
		})
	}
}
