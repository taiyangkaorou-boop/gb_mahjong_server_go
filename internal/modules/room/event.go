package room

// BaseEvent 提供最小公共事件结构，方便后续扩展具体领域事件。
type BaseEvent struct {
	Name string
}

// EventName 返回事件名，便于广播、落库和问题排查。
func (e BaseEvent) EventName() string {
	return e.Name
}

// RoomCreatedEvent 表示房间已经创建完成。
type RoomCreatedEvent struct {
	BaseEvent
	RoomID int64
}

// RoomSnapshotChangedEvent 表示房间快照已发生变化，应触发刷新。
type RoomSnapshotChangedEvent struct {
	BaseEvent
	RoomID int64
}

// PlayerJoinedDomainEvent 表示有玩家加入房间。
type PlayerJoinedDomainEvent struct {
	BaseEvent
	RoomID int64
	UserID int64
}

// PlayerLeftDomainEvent 表示有玩家离开房间。
type PlayerLeftDomainEvent struct {
	BaseEvent
	RoomID int64
	UserID int64
}

// MemberStateChangedEvent 表示某个成员在等待阶段切换了状态。
type MemberStateChangedEvent struct {
	BaseEvent
	RoomID int64
	UserID int64
	State  MemberState
}

// RoomDissolvedDomainEvent 表示房间已经进入解散终态。
type RoomDissolvedDomainEvent struct {
	BaseEvent
	RoomID int64
}
