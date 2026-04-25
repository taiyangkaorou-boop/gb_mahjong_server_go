package room

import (
	"errors"
	"time"
)

// const 块集中定义 room 模块对外复用的默认配置常量。
const (
	// DefaultRuleSet 是 V1 默认使用的规则版本字符串。
	DefaultRuleSet = "gb1998-online-v1"
	// DefaultMaxPlayers 是 V1 房间默认人数上限。
	DefaultMaxPlayers int32 = 4
	// DefaultRoundsLimit 是 V1 默认一房一局的局数配置。
	DefaultRoundsLimit int32 = 1
	// DefaultRoomCodeLength 是人类输入房间码的固定长度。
	DefaultRoomCodeLength = 6
)

// var 块集中定义 room 模块对外暴露的稳定领域错误。
var (
	// ErrRoomNotFound 表示指定房间不存在或已不可见。
	ErrRoomNotFound = errors.New("room not found")
	// ErrRoomFull 表示房间当前人数已经达到上限。
	ErrRoomFull = errors.New("room is full")
	// ErrAlreadyInRoom 表示用户已经在某个活跃房间中。
	ErrAlreadyInRoom = errors.New("user already in room")
	// ErrRoomNotJoinable 表示当前房间状态不允许继续加入。
	ErrRoomNotJoinable = errors.New("room is not joinable")
	// ErrRoomNotWaiting 表示当前房间不处于可准备的等待状态。
	ErrRoomNotWaiting = errors.New("room is not waiting")
	// ErrNotRoomOwner 表示当前用户没有房主权限。
	ErrNotRoomOwner = errors.New("user is not room owner")
	// ErrRoomMemberNotFound 表示当前用户不在该房间成员列表中。
	ErrRoomMemberNotFound = errors.New("room member not found")
	// ErrRoomCodeConflict 表示生成的房间码与现有房间冲突。
	ErrRoomCodeConflict = errors.New("room code already exists")
	// ErrSeatOccupied 表示选中的座位已被占用，通常只在并发写入时出现。
	ErrSeatOccupied = errors.New("seat already occupied")
	// ErrInvalidRoomInput 表示房间请求参数不满足最小约束。
	ErrInvalidRoomInput = errors.New("invalid room input")
	// ErrInvalidAction 表示当前对局动作与最新动作窗口不匹配。
	ErrInvalidAction = errors.New("invalid action")
)

// State 表示房间在领域层中的生命周期状态。
type State string

// const 块集中定义房间生命周期状态枚举值。
const (
	// StateWaiting 表示房间仍处于组局等待阶段。
	StateWaiting State = "WAITING"
	// StatePlaying 表示房间已经进入对局阶段。
	StatePlaying State = "PLAYING"
	// StateDissolved 表示房间已经被解散，不再允许继续操作。
	StateDissolved State = "DISSOLVED"
)

// MemberState 表示成员在房间内的状态流转。
type MemberState string

// const 块集中定义房间成员状态枚举值。
const (
	// MemberStateJoined 表示成员已进入房间但尚未准备。
	MemberStateJoined MemberState = "JOINED"
	// MemberStateReady 表示成员在等待阶段已准备。
	MemberStateReady MemberState = "READY"
	// MemberStatePlaying 表示成员已进入正式对局。
	MemberStatePlaying MemberState = "PLAYING"
	// MemberStateDisconnected 表示成员临时断线，但理论上仍占座。
	MemberStateDisconnected MemberState = "DISCONNECTED"
	// MemberStateLeft 表示成员已离开房间。
	MemberStateLeft MemberState = "LEFT"
)

// Room 表示房间元数据及对外可见摘要字段。
type Room struct {
	ID           int64
	RoomCode     string
	OwnerUserID  int64
	State        State
	IsPublic     bool
	MaxPlayers   int32
	RuleSet      string
	RoundsLimit  int32
	AllowMidJoin bool
	CurrentUsers int32
	CreatedAt    time.Time
	UpdatedAt    time.Time
	ClosedAt     *time.Time
}

// Member 表示房间成员及其座位、在线状态等快照信息。
type Member struct {
	RoomID      int64
	UserID      int64
	Username    string
	SeatNo      int32
	MemberState MemberState
	IsOwner     bool
	IsOnline    bool
	JoinedAt    time.Time
	LeftAt      *time.Time
}

// Snapshot 表示房间和成员列表组成的完整可恢复视图。
type Snapshot struct {
	Room    Room
	Members []Member
}

// ListRoomsInput 描述大厅列房所需的分页与过滤参数。
type ListRoomsInput struct {
	Limit      int32
	Offset     int32
	PublicOnly bool
}

// CreateRoomInput 描述创建房间时允许客户端提交的配置项。
type CreateRoomInput struct {
	OwnerUserID   int64
	IsPublic      bool
	MaxPlayers    int32
	RuleSet       string
	RoundsLimit   int32
	AllowMidJoin  bool
	PreferredCode string
}

// JoinRoomInput 支持按房间主键或房间码加入房间。
type JoinRoomInput struct {
	UserID   int64
	RoomID   int64
	RoomCode string
}

// LeaveRoomInput 描述主动离开房间请求。
type LeaveRoomInput struct {
	UserID int64
	RoomID int64
}

// ReadyInput 描述准备或取消准备操作。
type ReadyInput struct {
	UserID int64
	RoomID int64
}

// DissolveRoomInput 描述房主发起解散房间操作。
type DissolveRoomInput struct {
	UserID int64
	RoomID int64
}

// DiscardTileInput 描述当前轮玩家提交的出牌动作。
type DiscardTileInput struct {
	UserID   int64
	RoomID   int64
	ActionID string
	TileCode uint32
}

// ClaimActionInput 描述玩家对最新弃牌提交的动作声明。
type ClaimActionInput struct {
	UserID     int64
	RoomID     int64
	ActionID   string
	ActionType string
	TileCodes  []uint32
}

// PassActionInput 描述玩家对当前动作窗口显式放弃。
type PassActionInput struct {
	UserID   int64
	RoomID   int64
	ActionID string
}
