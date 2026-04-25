package room

// BaseCommand 提供最小公共命令结构，方便早期原型统一实现接口。
type BaseCommand struct {
	Name string
}

// CommandName 返回命令名，便于日志和调试输出统一识别。
func (c BaseCommand) CommandName() string {
	return c.Name
}

// CreateRoomCommand 表示创建房间请求在未来 Actor 链路中的命令形态。
type CreateRoomCommand struct {
	BaseCommand
	Input CreateRoomInput
}

// JoinRoomCommand 表示加入房间请求在未来 Actor 链路中的命令形态。
type JoinRoomCommand struct {
	BaseCommand
	Input JoinRoomInput
}

// LeaveRoomCommand 表示离开房间请求在未来 Actor 链路中的命令形态。
type LeaveRoomCommand struct {
	BaseCommand
	Input LeaveRoomInput
}

// ReadyCommand 表示成员准备操作的命令形态。
type ReadyCommand struct {
	BaseCommand
	Input ReadyInput
}

// CancelReadyCommand 表示取消准备操作的命令形态。
type CancelReadyCommand struct {
	BaseCommand
	Input ReadyInput
}

// DissolveRoomCommand 表示房主解散房间操作的命令形态。
type DissolveRoomCommand struct {
	BaseCommand
	Input DissolveRoomInput
}

// DiscardTileCommand 表示当前轮玩家提交的出牌命令。
type DiscardTileCommand struct {
	BaseCommand
	Input DiscardTileInput
}

// ClaimActionCommand 表示玩家对最新弃牌提交的动作声明命令。
type ClaimActionCommand struct {
	BaseCommand
	Input ClaimActionInput
}

// PassActionCommand 表示玩家放弃当前响应窗口的命令。
type PassActionCommand struct {
	BaseCommand
	Input PassActionInput
}
