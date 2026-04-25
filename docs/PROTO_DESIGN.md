# PROTO_DESIGN.md

# 国标麻将后端 V1 协议设计文档

## 1. 文档目标

本文档冻结自建路线 M1 的协议边界，覆盖：

- proto 文件拆分
- WebSocket Envelope 设计
- Request / Response / Event 语义
- 错误码约定
- 鉴权前白名单消息
- snapshot / action / seq 基本规则

本项目采用 **WebSocket + Protobuf 二进制消息**。

---

## 2. Proto 文件划分

协议文件位于 `/proto`：

```text
proto/common.proto
proto/ws_envelope.proto
proto/auth.proto
proto/lobby.proto
proto/room.proto
proto/game.proto
proto/history.proto
```

生成后的 Go 文件位于：

```text
internal/gen/proto/*.pb.go
```

生成命令：

```bash
./scripts/gen_proto.sh
```

---

## 3. 总体设计

### 3.1 传输方式

- 客户端与服务端通过单条 WebSocket 长连接通信。
- 所有业务消息都使用 protobuf 二进制编码。
- 当前阶段只接受二进制 frame，不接受文本 frame。

### 3.2 Envelope 原则

- 客户端统一使用 `ClientEnvelope`。
- 服务端统一使用 `ServerEnvelope`。
- 一个 envelope 只能承载一个具体 payload。
- 客户端请求必须携带 `request_id`，服务端响应回显该值。
- 服务端对每条下行消息分配连接内递增的 `seq`。

### 3.3 Request / Response / Event 边界

- `XxxRequest`：客户端主动请求。
- `XxxResponse`：服务端针对请求返回的直接响应。
- `XxxEvent`：服务端主动推送的领域事件。

命名禁止使用：`Req`、`Resp`、`Msg`、`Data`、`Notify1` 等模糊形式。

---

## 4. Envelope 字段约定

### 4.1 ClientEnvelope

关键字段：

- `request_id`：请求唯一标识，用于响应匹配与日志排查。
- `client_ts_ms`：客户端发送时间戳，可选。
- `payload`：具体请求体，`oneof` 只能出现一个。

### 4.2 ServerEnvelope

关键字段：

- `request_id`：响应时回显对应请求 ID；主动事件可为空。
- `seq`：连接内单调递增序号。
- `server_ts_ms`：服务端发送时间戳。
- `error`：失败时返回的统一错误对象。
- `payload`：响应体或事件体。

---

## 5. 鉴权规则

未鉴权连接只允许发送以下请求：

- `RegisterRequest`
- `LoginRequest`
- `AuthenticateSessionRequest`

其余消息都必须在 socket 绑定已登录 session 后才能发送。

---

## 6. 错误码约定

错误码定义于 `proto/common.proto` 中的 `ErrorCode`。

当前冻结值：

- `ERROR_CODE_BAD_REQUEST`
- `ERROR_CODE_UNAUTHORIZED`
- `ERROR_CODE_FORBIDDEN`
- `ERROR_CODE_NOT_FOUND`
- `ERROR_CODE_CONFLICT`
- `ERROR_CODE_INTERNAL`
- `ERROR_CODE_ROOM_FULL`
- `ERROR_CODE_INVALID_ACTION`
- `ERROR_CODE_SESSION_EXPIRED`

使用规则：

- transport 层和 handler 层都只能返回枚举错误码，不直接暴露内部错误类型给客户端。
- `error.message` 可读但不作为客户端分支逻辑依据。

---

## 7. 核心公共消息

### 7.1 common.proto

定义跨模块共享结构：

- `ErrorInfo`
- `UserInfo`
- `RoomInfo`
- `RoomMemberInfo`
- `RoomSnapshot`
- `Tile`
- `ActionType`
- `ActionOption`
- `MatchSnapshot`

### 7.2 Snapshot 规则

- `RoomSnapshot` 是房间完整可见状态。
- `MatchSnapshot` 是对局完整可见状态。
- snapshot 用于加入房间、重连恢复和全量状态刷新。

---

## 8. 模块协议边界

### 8.1 auth.proto

包含：

- `RegisterRequest/Response`
- `LoginRequest/Response`
- `AuthenticateSessionRequest/Response`
- `LogoutRequest/Response`

### 8.2 lobby.proto

包含：

- 房间列表查询
- 邀请发送/接受/拒绝
- `InviteReceivedEvent`

### 8.3 room.proto

包含：

- 创建房间
- 加入房间
- 离开房间
- 准备 / 取消准备
- 解散房间
- 房间快照和成员变更事件

### 8.4 game.proto

包含：

- 出牌
- 响应动作
- Pass
- 重连快照
- 开局、打牌、操作窗口、结算事件

### 8.5 history.proto

包含：

- 战绩列表查询
- 单局明细查询
- 对局事件视图

---

## 9. 工具链要求

- 本地必须安装 `protoc`。
- 本地必须安装 `protoc-gen-go`。
- `scripts/gen_proto.sh` 会显式把 `$(go env GOPATH)/bin` 加入 `PATH`。

M1 完成定义：

- 所有业务消息都映射到确定 proto 文件。
- `ClientEnvelope` / `ServerEnvelope` 冻结。
- `request_id`、`seq`、`error_code`、`snapshot` 基础语义冻结。
- `internal/gen/proto/*.pb.go` 可稳定生成。
