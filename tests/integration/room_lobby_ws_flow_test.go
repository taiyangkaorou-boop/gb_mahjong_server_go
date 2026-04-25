package integration_test

import (
	"testing"

	pb "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/gen/proto"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/tests/testkit"
)

// TestLobbyAndRoomWebSocketFlow 验证 M3 阶段大厅、邀请和房间生命周期的最小闭环。
func TestLobbyAndRoomWebSocketFlow(t *testing.T) {
	pg := testkit.StartPostgres(t)
	db := pg.OpenDB(t)
	testkit.ApplyAuthSchemaUp(t, db)
	testkit.ApplyRoomSchemaUp(t, db)

	redis := testkit.StartRedis(t)
	server := testkit.StartRealtimeServer(t, db, redis.Addr)

	ownerClient := testkit.DialWS(t, server.WSURL)
	guestClient := testkit.DialWS(t, server.WSURL)
	ownerLogin := mustRegisterAndLogin(t, ownerClient, "room-owner", "secret123")
	guestLogin := mustRegisterAndLogin(t, guestClient, "room-guest", "secret123")

	createResp := ownerClient.Request(t, &pb.ClientEnvelope{
		RequestId: "create-room",
		Payload: &pb.ClientEnvelope_CreateRoomRequest{CreateRoomRequest: &pb.CreateRoomRequest{
			IsPublic:   true,
			MaxPlayers: 4,
		}},
	})
	if createResp.GetError() != nil {
		t.Fatalf("创建房间失败: %+v", createResp.GetError())
	}
	createdSnapshot := createResp.GetCreateRoomResponse().GetRoomSnapshot()
	roomID := createdSnapshot.GetRoom().GetRoomId()
	if roomID == 0 || createdSnapshot.GetRoom().GetCurrentPlayers() != 1 {
		t.Fatalf("创建房间返回的快照不符合预期: %+v", createdSnapshot)
	}

	listResp := guestClient.Request(t, &pb.ClientEnvelope{
		RequestId: "list-rooms",
		Payload: &pb.ClientEnvelope_ListRoomsRequest{ListRoomsRequest: &pb.ListRoomsRequest{
			Limit:      10,
			PublicOnly: true,
		}},
	})
	if listResp.GetError() != nil {
		t.Fatalf("大厅列房失败: %+v", listResp.GetError())
	}
	if len(listResp.GetListRoomsResponse().GetRooms()) != 1 || listResp.GetListRoomsResponse().GetRooms()[0].GetRoomId() != roomID {
		t.Fatalf("大厅列房结果不符合预期: %+v", listResp.GetListRoomsResponse())
	}

	inviteResp := ownerClient.Request(t, &pb.ClientEnvelope{
		RequestId: "invite-user",
		Payload: &pb.ClientEnvelope_InviteUserRequest{InviteUserRequest: &pb.InviteUserRequest{
			RoomId:        roomID,
			InviteeUserId: guestLogin.GetUser().GetUserId(),
		}},
	})
	if inviteResp.GetError() != nil {
		t.Fatalf("发送邀请失败: %+v", inviteResp.GetError())
	}
	inviteID := inviteResp.GetInviteUserResponse().GetInviteId()
	if inviteID == 0 {
		t.Fatal("邀请成功后应返回 invite_id")
	}

	acceptResp := guestClient.Request(t, &pb.ClientEnvelope{
		RequestId: "accept-invite",
		Payload: &pb.ClientEnvelope_AcceptInviteRequest{AcceptInviteRequest: &pb.AcceptInviteRequest{
			InviteId: inviteID,
		}},
	})
	if acceptResp.GetError() != nil {
		t.Fatalf("接受邀请失败: %+v", acceptResp.GetError())
	}
	acceptedSnapshot := acceptResp.GetAcceptInviteResponse().GetRoomSnapshot()
	if acceptedSnapshot.GetRoom().GetCurrentPlayers() != 2 || len(acceptedSnapshot.GetMembers()) != 2 {
		t.Fatalf("接受邀请后的房间快照不符合预期: %+v", acceptedSnapshot)
	}

	readyResp := guestClient.Request(t, &pb.ClientEnvelope{
		RequestId: "ready",
		Payload: &pb.ClientEnvelope_ReadyRequest{ReadyRequest: &pb.ReadyRequest{
			RoomId: roomID,
		}},
	})
	if readyResp.GetError() != nil {
		t.Fatalf("准备失败: %+v", readyResp.GetError())
	}
	readySnapshot := readyResp.GetReadyResponse().GetRoomSnapshot()
	if state := memberStateByUserID(readySnapshot.GetMembers(), guestLogin.GetUser().GetUserId()); state != pb.RoomMemberState_ROOM_MEMBER_STATE_READY {
		t.Fatalf("guest 准备后的成员状态不符合预期: %+v", readySnapshot.GetMembers())
	}

	dissolveResp := ownerClient.Request(t, &pb.ClientEnvelope{
		RequestId: "dissolve-room",
		Payload: &pb.ClientEnvelope_DissolveRoomRequest{DissolveRoomRequest: &pb.DissolveRoomRequest{
			RoomId: roomID,
		}},
	})
	if dissolveResp.GetError() != nil {
		t.Fatalf("解散房间失败: %+v", dissolveResp.GetError())
	}

	listAfterDissolve := ownerClient.Request(t, &pb.ClientEnvelope{
		RequestId: "list-after-dissolve",
		Payload: &pb.ClientEnvelope_ListRoomsRequest{ListRoomsRequest: &pb.ListRoomsRequest{
			Limit:      10,
			PublicOnly: true,
		}},
	})
	if listAfterDissolve.GetError() != nil {
		t.Fatalf("解散后大厅列房失败: %+v", listAfterDissolve.GetError())
	}
	if len(listAfterDissolve.GetListRoomsResponse().GetRooms()) != 0 {
		t.Fatalf("解散后的房间不应继续出现在大厅中: %+v", listAfterDissolve.GetListRoomsResponse())
	}

	if ownerLogin.GetUser().GetUserId() == 0 {
		t.Fatal("owner 登录返回用户 ID 不应为 0")
	}
}

// memberStateByUserID 从成员列表中提取指定用户的房间状态，便于断言。
func memberStateByUserID(members []*pb.RoomMemberInfo, userID int64) pb.RoomMemberState {
	for _, member := range members {
		if member.GetUserId() == userID {
			return member.GetMemberState()
		}
	}
	return pb.RoomMemberState_ROOM_MEMBER_STATE_UNSPECIFIED
}
