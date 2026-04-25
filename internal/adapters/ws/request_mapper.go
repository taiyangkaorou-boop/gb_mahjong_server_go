package ws

import (
	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// discardInputFromProto 把协议层出牌请求映射为 room 模块输入对象。
func discardInputFromProto(userID int64, req *pb.DiscardTileRequest) room.DiscardTileInput {
	tileCode := uint32(0)
	if req.GetTile() != nil {
		tileCode = req.GetTile().GetCode()
	}
	return room.DiscardTileInput{
		UserID:   userID,
		RoomID:   req.GetRoomId(),
		ActionID: req.GetActionId(),
		TileCode: tileCode,
	}
}

// claimInputFromProto 把协议层动作声明请求映射为 room 模块输入对象。
func claimInputFromProto(userID int64, req *pb.ClaimActionRequest) room.ClaimActionInput {
	return room.ClaimActionInput{
		UserID:     userID,
		RoomID:     req.GetRoomId(),
		ActionID:   req.GetActionId(),
		ActionType: claimActionTypeToRoom(req.GetActionType()),
		TileCodes:  tileCodesFromProto(req.GetTiles()),
	}
}

// passInputFromProto 把协议层 PASS 请求映射为 room 模块输入对象。
func passInputFromProto(userID int64, req *pb.PassActionRequest) room.PassActionInput {
	return room.PassActionInput{
		UserID:   userID,
		RoomID:   req.GetRoomId(),
		ActionID: req.GetActionId(),
	}
}

// tileCodesFromProto 提取协议层牌对象中的紧凑编码。
func tileCodesFromProto(tiles []*pb.Tile) []uint32 {
	codes := make([]uint32, 0, len(tiles))
	for _, tile := range tiles {
		if tile == nil {
			continue
		}
		codes = append(codes, tile.GetCode())
	}
	return codes
}

// claimActionTypeToRoom 把 proto 动作枚举转换为 room 输入层使用的紧凑字符串。
func claimActionTypeToRoom(actionType pb.ActionType) string {
	switch actionType {
	case pb.ActionType_ACTION_TYPE_HU:
		return "HU"
	case pb.ActionType_ACTION_TYPE_PASS:
		return "PASS"
	case pb.ActionType_ACTION_TYPE_DISCARD:
		return "DISCARD"
	case pb.ActionType_ACTION_TYPE_CHI:
		return "CHI"
	case pb.ActionType_ACTION_TYPE_PENG:
		return "PENG"
	case pb.ActionType_ACTION_TYPE_GANG:
		return "GANG"
	default:
		return ""
	}
}
