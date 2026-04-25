package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/infra/postgres"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/lobby"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/tests/testkit"
)

// TestInviteRepositoryLifecycle 验证 room_invites 的创建、查询和状态更新。
func TestInviteRepositoryLifecycle(t *testing.T) {
	pg := testkit.StartPostgres(t)
	db := pg.OpenDB(t)
	testkit.ApplyAuthSchemaUp(t, db)
	testkit.ApplyRoomSchemaUp(t, db)

	if !testkit.TableExists(t, db, "room_invites") {
		t.Fatal("room migration 执行后应创建 room_invites 表")
	}

	ctx := context.Background()
	roomRepo := postgres.NewRoomRepository(db)
	inviteRepo := postgres.NewInviteRepository(db)
	owner := mustCreateUser(t, db, "invite-owner")
	invitee := mustCreateUser(t, db, "invitee")
	now := time.Now().UTC().Truncate(time.Second)

	roomID, err := roomRepo.CreateRoom(ctx, room.Room{
		RoomCode:     "ROOM02",
		OwnerUserID:  owner.ID,
		State:        room.StateWaiting,
		IsPublic:     false,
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

	created, err := inviteRepo.Create(ctx, lobby.Invite{
		RoomID:        roomID,
		InviterUserID: owner.ID,
		InviteeUserID: invitee.ID,
		Status:        lobby.InviteStatusPending,
		ExpiredAt:     now.Add(5 * time.Minute),
		CreatedAt:     now,
	})
	if err != nil {
		t.Fatalf("Create 返回错误: %v", err)
	}
	if created.ID == 0 || created.RoomCode != "ROOM02" || created.InviterUsername != "invite-owner" {
		t.Fatalf("创建后的邀请对象不符合预期: %+v", created)
	}

	pending, err := inviteRepo.GetPendingByRoomAndInvitee(ctx, roomID, invitee.ID)
	if err != nil {
		t.Fatalf("GetPendingByRoomAndInvitee 返回错误: %v", err)
	}
	if pending.ID != created.ID {
		t.Fatalf("待处理邀请不符合预期: got %d want %d", pending.ID, created.ID)
	}

	handledAt := now.Add(time.Minute)
	if err := inviteRepo.UpdateStatus(ctx, created.ID, lobby.InviteStatusAccepted, &handledAt); err != nil {
		t.Fatalf("UpdateStatus 返回错误: %v", err)
	}

	reloaded, err := inviteRepo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID 返回错误: %v", err)
	}
	if reloaded.Status != lobby.InviteStatusAccepted || reloaded.HandledAt == nil || !reloaded.HandledAt.Equal(handledAt) {
		t.Fatalf("邀请状态更新后不符合预期: %+v", reloaded)
	}
}
