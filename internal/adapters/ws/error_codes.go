package ws

import (
	"database/sql"
	"errors"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/lobby"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// mapError 统一做传输层错误翻译，
// 让各 handler 只关心业务分支，同时保证客户端看到稳定的协议错误码。
func mapError(err error) *pb.ErrorInfo {
	if err == nil {
		return nil
	}

	switch {
	case errors.Is(err, auth.ErrInvalidInput):
		return &pb.ErrorInfo{Code: pb.ErrorCode_ERROR_CODE_BAD_REQUEST, Message: err.Error()}
	case errors.Is(err, room.ErrInvalidRoomInput), errors.Is(err, room.ErrRoomNotJoinable), errors.Is(err, room.ErrRoomNotWaiting), errors.Is(err, room.ErrSeatOccupied), errors.Is(err, lobby.ErrInviteExpired), errors.Is(err, lobby.ErrInviteeOffline), errors.Is(err, lobby.ErrSelfInvite):
		return &pb.ErrorInfo{Code: pb.ErrorCode_ERROR_CODE_BAD_REQUEST, Message: err.Error()}
	case errors.Is(err, auth.ErrUnauthorized), errors.Is(err, auth.ErrInvalidCredentials):
		return &pb.ErrorInfo{Code: pb.ErrorCode_ERROR_CODE_UNAUTHORIZED, Message: err.Error()}
	case errors.Is(err, room.ErrNotRoomOwner):
		return &pb.ErrorInfo{Code: pb.ErrorCode_ERROR_CODE_FORBIDDEN, Message: err.Error()}
	case errors.Is(err, room.ErrRoomNotFound), errors.Is(err, room.ErrRoomMemberNotFound), errors.Is(err, lobby.ErrInviteNotFound):
		return &pb.ErrorInfo{Code: pb.ErrorCode_ERROR_CODE_NOT_FOUND, Message: err.Error()}
	case errors.Is(err, sql.ErrNoRows):
		return &pb.ErrorInfo{Code: pb.ErrorCode_ERROR_CODE_NOT_FOUND, Message: err.Error()}
	case errors.Is(err, auth.ErrUsernameTaken):
		return &pb.ErrorInfo{Code: pb.ErrorCode_ERROR_CODE_CONFLICT, Message: err.Error()}
	case errors.Is(err, room.ErrAlreadyInRoom), errors.Is(err, room.ErrRoomCodeConflict), errors.Is(err, lobby.ErrInviteDuplicate), errors.Is(err, lobby.ErrInviteAlreadyHandled):
		return &pb.ErrorInfo{Code: pb.ErrorCode_ERROR_CODE_CONFLICT, Message: err.Error()}
	case errors.Is(err, room.ErrInvalidAction):
		return &pb.ErrorInfo{Code: pb.ErrorCode_ERROR_CODE_INVALID_ACTION, Message: err.Error()}
	case errors.Is(err, room.ErrRoomFull):
		return &pb.ErrorInfo{Code: pb.ErrorCode_ERROR_CODE_ROOM_FULL, Message: err.Error()}
	case errors.Is(err, auth.ErrSessionExpired):
		return &pb.ErrorInfo{Code: pb.ErrorCode_ERROR_CODE_SESSION_EXPIRED, Message: err.Error()}
	default:
		return &pb.ErrorInfo{Code: pb.ErrorCode_ERROR_CODE_INTERNAL, Message: err.Error()}
	}
}
