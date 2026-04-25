package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/infra/postgres"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/tests/testkit"
)

// TestRoomRepositoryLifecycle 验证 rooms / room_members 持久化的主路径行为。
func TestRoomRepositoryLifecycle(t *testing.T) {
	pg := testkit.StartPostgres(t)
	db := pg.OpenDB(t)
	testkit.ApplyAuthSchemaUp(t, db)
	testkit.ApplyRoomSchemaUp(t, db)

	if !testkit.TableExists(t, db, "rooms") || !testkit.TableExists(t, db, "room_members") {
		t.Fatal("room migration 执行后应创建 rooms 和 room_members 表")
	}

	ctx := context.Background()
	repo := postgres.NewRoomRepository(db)
	owner := mustCreateUser(t, db, "room-owner")
	guest := mustCreateUser(t, db, "room-guest")
	now := time.Now().UTC().Truncate(time.Second)

	roomID, err := repo.CreateRoom(ctx, room.Room{
		RoomCode:     "ROOM01",
		OwnerUserID:  owner.ID,
		State:        room.StateWaiting,
		IsPublic:     true,
		MaxPlayers:   4,
		RuleSet:      room.DefaultRuleSet,
		RoundsLimit:  1,
		AllowMidJoin: false,
		CreatedAt:    now,
		UpdatedAt:    now,
	}, owner.ID, now)
	if err != nil {
		t.Fatalf("CreateRoom 返回错误: %v", err)
	}

	current, err := repo.GetRoomByID(ctx, roomID)
	if err != nil {
		t.Fatalf("GetRoomByID 返回错误: %v", err)
	}
	if current.RoomCode != "ROOM01" || current.CurrentUsers != 1 {
		t.Fatalf("GetRoomByID 返回结果不符合预期: %+v", current)
	}

	publicRooms, err := repo.ListRooms(ctx, room.ListRoomsInput{Limit: 10, PublicOnly: true})
	if err != nil {
		t.Fatalf("ListRooms 返回错误: %v", err)
	}
	if len(publicRooms) != 1 || publicRooms[0].ID != roomID {
		t.Fatalf("ListRooms 结果不符合预期: %+v", publicRooms)
	}

	if err := repo.AddMember(ctx, roomID, guest.ID, 2, now.Add(time.Minute)); err != nil {
		t.Fatalf("AddMember 返回错误: %v", err)
	}
	if err := repo.SetMemberState(ctx, roomID, guest.ID, room.MemberStateReady); err != nil {
		t.Fatalf("SetMemberState 返回错误: %v", err)
	}

	snapshot, err := repo.GetSnapshot(ctx, roomID)
	if err != nil {
		t.Fatalf("GetSnapshot 返回错误: %v", err)
	}
	if snapshot.Room.CurrentUsers != 2 {
		t.Fatalf("快照中的活跃人数不符合预期: %+v", snapshot.Room)
	}
	guestMember := findRoomMember(snapshot.Members, guest.ID)
	if guestMember == nil || guestMember.MemberState != room.MemberStateReady || guestMember.SeatNo != 2 {
		t.Fatalf("guest 成员快照不符合预期: %+v", snapshot.Members)
	}

	if err := repo.TransferOwnership(ctx, roomID, guest.ID, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("TransferOwnership 返回错误: %v", err)
	}
	if err := repo.LeaveMember(ctx, roomID, owner.ID, now.Add(3*time.Minute)); err != nil {
		t.Fatalf("LeaveMember 返回错误: %v", err)
	}
	if err := repo.RejoinMember(ctx, roomID, owner.ID, 3, now.Add(4*time.Minute)); err != nil {
		t.Fatalf("RejoinMember 返回错误: %v", err)
	}

	rejoinedSnapshot, err := repo.GetSnapshot(ctx, roomID)
	if err != nil {
		t.Fatalf("重新读取快照失败: %v", err)
	}
	ownerMember := findRoomMember(rejoinedSnapshot.Members, owner.ID)
	if ownerMember == nil || ownerMember.MemberState != room.MemberStateJoined || ownerMember.SeatNo != 3 {
		t.Fatalf("owner 重入后的成员快照不符合预期: %+v", rejoinedSnapshot.Members)
	}
	if rejoinedSnapshot.Room.OwnerUserID != guest.ID {
		t.Fatalf("房主迁移后应是 guest，实际为: %d", rejoinedSnapshot.Room.OwnerUserID)
	}

	closedAt := now.Add(5 * time.Minute)
	if err := repo.MarkAllMembersLeft(ctx, roomID, closedAt); err != nil {
		t.Fatalf("MarkAllMembersLeft 返回错误: %v", err)
	}
	if err := repo.UpdateRoomLifecycle(ctx, roomID, guest.ID, room.StateDissolved, closedAt, &closedAt); err != nil {
		t.Fatalf("UpdateRoomLifecycle 返回错误: %v", err)
	}

	dissolved, err := repo.GetRoomByID(ctx, roomID)
	if err != nil {
		t.Fatalf("读取解散后的房间失败: %v", err)
	}
	if dissolved.State != room.StateDissolved || dissolved.CurrentUsers != 0 {
		t.Fatalf("解散后的房间状态不符合预期: %+v", dissolved)
	}
}

// findRoomMember 从仓储返回的成员快照中定位指定用户，减少重复遍历代码。
func findRoomMember(members []room.Member, userID int64) *room.Member {
	for i := range members {
		if members[i].UserID == userID {
			return &members[i]
		}
	}
	return nil
}
