package lobby

import (
	"errors"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/room"
)

// const 块集中定义大厅邀请流程使用的默认配置常量。
const (
	// DefaultInviteTTL 是 V1 邀请记录默认有效期。
	DefaultInviteTTL = 5 * time.Minute
)

// var 块集中定义 lobby 模块对外暴露的稳定领域错误。
var (
	// ErrInviteNotFound 表示指定邀请不存在。
	ErrInviteNotFound = errors.New("invite not found")
	// ErrInviteExpired 表示邀请已经超时，不能再被接受。
	ErrInviteExpired = errors.New("invite expired")
	// ErrInviteAlreadyHandled 表示邀请已被处理过，不能重复操作。
	ErrInviteAlreadyHandled = errors.New("invite already handled")
	// ErrInviteDuplicate 表示同一房间对同一用户已经存在待处理邀请。
	ErrInviteDuplicate = errors.New("pending invite already exists")
	// ErrInviteeOffline 表示目标玩家当前不在线，不允许发邀请。
	ErrInviteeOffline = errors.New("invitee is offline")
	// ErrSelfInvite 表示玩家不能邀请自己进入自己的房间。
	ErrSelfInvite = errors.New("cannot invite self")
)

// InviteStatus 表示邀请记录在生命周期中的状态。
type InviteStatus string

// const 块集中定义邀请记录的生命周期状态枚举值。
const (
	// InviteStatusPending 表示邀请尚未被处理。
	InviteStatusPending InviteStatus = "PENDING"
	// InviteStatusAccepted 表示邀请已被接受。
	InviteStatusAccepted InviteStatus = "ACCEPTED"
	// InviteStatusRejected 表示邀请已被拒绝。
	InviteStatusRejected InviteStatus = "REJECTED"
	// InviteStatusExpired 表示邀请已超时失效。
	InviteStatusExpired InviteStatus = "EXPIRED"
	// InviteStatusCanceled 表示邀请被主动取消，预留给后续扩展。
	InviteStatusCanceled InviteStatus = "CANCELED"
)

// Invite 表示大厅邀请流程中的完整领域对象。
type Invite struct {
	ID              int64
	RoomID          int64
	RoomCode        string
	InviterUserID   int64
	InviterUsername string
	InviteeUserID   int64
	Status          InviteStatus
	ExpiredAt       time.Time
	HandledAt       *time.Time
	CreatedAt       time.Time
}

// InviteUserInput 描述发送邀请请求。
type InviteUserInput struct {
	RoomID          int64
	InviterUserID   int64
	InviterUsername string
	InviteeUserID   int64
}

// AcceptInviteInput 描述接受邀请请求。
type AcceptInviteInput struct {
	InviteID      int64
	InviteeUserID int64
}

// RejectInviteInput 描述拒绝邀请请求。
type RejectInviteInput struct {
	InviteID      int64
	InviteeUserID int64
}

// ListRoomsInput 直接复用 room 模块的分页过滤参数。
type ListRoomsInput = room.ListRoomsInput
