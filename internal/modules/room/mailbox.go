package room

import "context"

// actorRequest 表示一次投递到房间邮箱中的命令执行请求。
type actorRequest struct {
	ctx      context.Context
	command  Command
	resultCh chan actorResult
}

// actorResult 表示房间 Actor 处理单个命令后的结果。
type actorResult struct {
	events []DomainEvent
	err    error
}
