package room

import "context"

// Command 表示所有进入 Room Actor 邮箱的外部动作。
type Command interface {
	CommandName() string
}

// DomainEvent 表示 Actor 串行处理命令后产出的领域事件。
type DomainEvent interface {
	EventName() string
}

// RoomActor 约束单房间串行状态修改入口。
type RoomActor interface {
	Submit(ctx context.Context, command Command) ([]DomainEvent, error)
}

// ActorManager 根据 roomID 路由到对应的单房间 Actor。
type ActorManager interface {
	Get(ctx context.Context, roomID int64) (RoomActor, error)
}
