# 国标麻将后端 V1 前端对接说明

本文档面向前端开发，目标是帮助客户端直接对照当前仓库里的真实协议与行为实现页面和状态管理。

文档依据当前实现整理，核心来源包括：

- `proto/*.proto`
- `internal/adapters/ws/*.go`
- `internal/modules/*`

---

## 1. 当前可用范围

当前后端已经具备以下前端可对接能力：

- 用户注册
- 用户登录
- 通过已有 `session_token` 恢复登录态
- 大厅列房
- 创建房间
- 房间码 / `room_id` 加房
- 邀请、接受邀请、拒绝邀请
- 离开房间
- 准备 / 取消准备
- 满员且全员准备后自动开局
- 最小对局主流程
- 断线重连快照恢复
- 战绩列表与单局详情查询

当前对局阶段的稳定动作只有：

- `DISCARD`
- `PASS`
- `HU`

当前仍然保留但**前端不要当成可用能力**的动作：

- `CHI`
- `PENG`
- `GANG`

这些动作的 proto 枚举已经冻结，但当前运行时会返回 `ERROR_CODE_INVALID_ACTION`。

---

## 2. 连接方式

### 2.1 传输协议

- 传输方式：`WebSocket`
- 路径：`GET /ws`
- 编码：`Protobuf`
- WebSocket frame 类型：**仅接受二进制**

客户端如果发送文本帧，服务端会返回错误。

### 2.2 连接用途

V1 约定所有业务消息都走**同一条 WebSocket 连接**：

- auth
- lobby
- room
- game
- history

HTTP 目前只保留健康检查：

- `GET /healthz`

---

## 3. 总封包协议

### 3.1 ClientEnvelope

客户端所有上行消息都要包在 `ClientEnvelope` 中。

关键字段：

- `request_id`
  - 客户端自定义请求唯一标识
  - 服务端会在对应响应里原样回显
  - 建议前端始终生成唯一值，例如 `uuid` 或递增字符串
- `client_ts_ms`
  - 可选
  - 客户端发送时的毫秒时间戳
- `payload`
  - `oneof`
  - 一次请求只能放一个具体请求体

### 3.2 ServerEnvelope

服务端所有下行消息都包在 `ServerEnvelope` 中。

关键字段：

- `request_id`
  - 对“请求对应的直接响应”会回显客户端的 `request_id`
  - 对“服务端主动事件”通常为空字符串
- `seq`
  - 服务端为**单条连接**分配的严格递增序号
  - 响应和事件都会有
  - 客户端可用来做调试、顺序检查、丢包排查
- `server_ts_ms`
  - 服务端发送毫秒时间戳
- `error`
  - 请求失败时填写
  - 请求成功时为空
- `payload`
  - `oneof`
  - 承载响应体或事件体

### 3.3 一个很重要的约定

对于房间和对局相关请求：

- **直接响应**主要用于确认“这次请求是否成功受理”
- **真正驱动界面刷新的数据**，很多时候来自后续事件

例如：

- `DiscardTileRequest` 成功后，直接响应通常没有业务 payload
- 真正要刷新 UI，需要等：
  - `TileDiscardedEvent`
  - `ActionWindowEvent`
  - `SettlementEvent`

所以前端不要把“收到响应”误认为“状态已经完整刷新”。

---

## 4. 鉴权规则

### 4.1 未鉴权连接允许发送的请求

未登录连接只允许发送：

- `RegisterRequest`
- `LoginRequest`
- `AuthenticateSessionRequest`

其余请求如果在未鉴权状态下发送，会被拒绝。

### 4.2 登录后的状态

登录成功后，当前 WebSocket 连接会绑定已登录主体。

有两种方式进入已鉴权状态：

1. `LoginRequest`
2. `AuthenticateSessionRequest`

### 4.3 session_token 使用方式

`LoginResponse.session_token` 是客户端后续需要持久化保存的不透明 token，用于：

- 新开连接恢复登录态
- 断线重连

推荐前端策略：

1. 首次登录成功后缓存 `session_token`
2. 后续连接建立后优先发送 `AuthenticateSessionRequest`
3. 成功后再进入大厅 / 房间恢复流程

---

## 5. 错误码

客户端必须基于 `ErrorInfo.code` 分支，不要依赖 `message` 文本。

当前稳定错误码如下：

| 错误码 | 含义 | 前端建议 |
| --- | --- | --- |
| `ERROR_CODE_BAD_REQUEST` | 请求参数非法或当前状态不允许该请求 | 提示参数或状态错误 |
| `ERROR_CODE_UNAUTHORIZED` | 未登录或登录态无效 | 跳转登录 / 重新鉴权 |
| `ERROR_CODE_FORBIDDEN` | 权限不足 | 提示无权限 |
| `ERROR_CODE_NOT_FOUND` | 房间 / 邀请 / 战绩等不存在 | 提示目标不存在 |
| `ERROR_CODE_CONFLICT` | 状态冲突，例如用户名占用、重复邀请、已在房间中 | 提示冲突 |
| `ERROR_CODE_INTERNAL` | 服务端内部错误 | 统一错误提示并可上报 |
| `ERROR_CODE_ROOM_FULL` | 房间已满 | 提示房间已满 |
| `ERROR_CODE_INVALID_ACTION` | 对局动作非法、过期、轮次不匹配 | 前端应丢弃本地旧操作窗口并等待新事件 |
| `ERROR_CODE_SESSION_EXPIRED` | session 已过期 | 清理 token 并要求重新登录 |

---

## 6. 核心公共数据结构

这些类型定义在 `proto/common.proto`。

### 6.1 UserInfo

公开用户信息：

- `user_id`
- `username`

### 6.2 RoomInfo

大厅列表和房间快照都会复用：

- `room_id`
- `room_code`
- `owner_user_id`
- `state`
- `is_public`
- `max_players`
- `rule_set`
- `rounds_limit`
- `allow_mid_join`
- `current_players`

### 6.3 RoomMemberInfo

房间成员 / 座位快照：

- `user_id`
- `username`
- `seat_no`
- `member_state`
- `is_owner`
- `is_online`

### 6.4 RoomSnapshot

房间完整快照：

- `room`
- `members`

前端可以把它作为**房间页的权威全量状态**。

### 6.5 Tile

只有一个字段：

- `code`

当前前端应把它视为**不透明牌编码**。  
也就是说：

- 前端可以展示、缓存、比较
- 但不要在前端写死国标规则逻辑去解释它的业务含义

### 6.6 ActionOption

动作窗口里的合法动作：

- `action_id`
- `action_type`
- `tiles`

前端所有对局操作都必须从这里取当前合法动作。

### 6.7 MatchSnapshot

断线重连和开局事件使用的对局快照：

- `match_id`
- `state`
- `current_turn_seat`
- `available_actions`
- `players`
- `hand_tiles`
- `latest_discard`
- `started_at_ms`

注意：

- `hand_tiles` 是**当前连接所属玩家自己的手牌视角**
- 不是房间所有玩家手牌

---

## 7. 模块职责

为了方便前端理解接口分层，可以按下面的模块来组织页面和状态。

### 7.1 auth 模块

职责：

- 注册
- 登录
- 恢复登录态
- 登出

前端页面：

- 登录页
- 注册页

### 7.2 lobby 模块

职责：

- 大厅列房
- 邀请入口
- 邀请接收

前端页面：

- 大厅页
- 邀请弹窗 / 通知

### 7.3 room 模块

职责：

- 创建房间
- 加入房间
- 离开房间
- 准备 / 取消准备
- 房间快照与成员事件

前端页面：

- 房间页
- 座位区
- 准备状态区

### 7.4 game 模块

职责：

- 自动开局
- 出牌
- 响应窗口
- 最小结算
- 重连恢复

前端页面：

- 对局桌面
- 操作按钮区
- 结算弹窗

### 7.5 history 模块

职责：

- 战绩列表
- 单局事件链详情

前端页面：

- 战绩页
- 战绩详情页

---

## 8. 接口清单

下面按模块列出前端真正会调用或接收的消息。

## 8.1 Auth

### 请求

| 请求 | 说明 | 直接响应 |
| --- | --- | --- |
| `RegisterRequest` | 注册账号 | `RegisterResponse` |
| `LoginRequest` | 用户名密码登录 | `LoginResponse` |
| `AuthenticateSessionRequest` | 用 token 恢复登录态 | `AuthenticateSessionResponse` |
| `LogoutRequest` | 登出当前连接绑定的 session | `LogoutResponse` |

### 关键字段

`LoginRequest`：

- `username`
- `password`
- `client_ip`
- `user_agent`

说明：

- 当前服务端登录链路优先使用 WebSocket 握手阶段记录的来源 IP 和 User-Agent
- 因此前端即使把 `client_ip`、`user_agent` 留空，也不会影响正常登录

`LoginResponse`：

- `user`
- `session_token`
- `expires_at_ms`

`AuthenticateSessionResponse`：

- `user`
- `expires_at_ms`

---

## 8.2 Lobby

### 请求

| 请求 | 说明 | 直接响应 | 可能伴随事件 |
| --- | --- | --- | --- |
| `ListRoomsRequest` | 分页列房 | `ListRoomsResponse` | 无 |
| `InviteUserRequest` | 邀请在线用户入房 | `InviteUserResponse` | 被邀请方收到 `InviteReceivedEvent` |
| `AcceptInviteRequest` | 接受邀请 | `AcceptInviteResponse` | 房间内成员收到房间事件 |
| `RejectInviteRequest` | 拒绝邀请 | `RejectInviteResponse` | 无 |

### 事件

`InviteReceivedEvent`

- 只推给被邀请用户
- 载荷为 `InviteInfo`

### 前端注意

- 邀请目标必须在线，否则会失败
- 接受邀请后会直接加入房间
- 接受邀请成功后不仅有 `AcceptInviteResponse`，房间内还会继续收到房间变更事件

---

## 8.3 Room

### 请求

| 请求 | 说明 | 直接响应 | 可能伴随事件 |
| --- | --- | --- | --- |
| `CreateRoomRequest` | 创建房间 | `CreateRoomResponse` | `RoomSnapshotEvent` |
| `JoinRoomRequest` | 通过 `room_id` 或 `room_code` 加房 | `JoinRoomResponse` | `PlayerJoinedEvent`、`RoomSnapshotEvent` |
| `LeaveRoomRequest` | 离房 | `LeaveRoomResponse` | `PlayerLeftEvent`、`RoomSnapshotEvent` |
| `ReadyRequest` | 准备 | `ReadyResponse` | `RoomSnapshotEvent`，满足条件时还会开局 |
| `CancelReadyRequest` | 取消准备 | `CancelReadyResponse` | `RoomSnapshotEvent` |
| `DissolveRoomRequest` | 解散房间 | `DissolveRoomResponse` | `RoomDissolvedEvent` |

### 事件

| 事件 | 说明 |
| --- | --- |
| `RoomSnapshotEvent` | 房间全量刷新 |
| `PlayerJoinedEvent` | 某人入房 |
| `PlayerLeftEvent` | 某人离房 |
| `RoomDissolvedEvent` | 房间已解散 |

### 前端注意

- `JoinRoomRequest` 的 `room_id` 和 `room_code` 二选一
- 当前没有 `StartGameRequest`
- **开局条件固定为：房间满员且全员 READY**
- `RoomSnapshot` 可以直接作为房间页权威状态

---

## 8.4 Game

### 当前真实行为

当前对局逻辑是最小闭环版本，前端需要按下面理解：

1. 房间满员且全员准备后自动开局
2. 收到 `MatchStartedEvent`
3. 当前轮玩家拿到 `available_actions`
4. 当前轮玩家发送 `DiscardTileRequest`
5. 服务端广播 `TileDiscardedEvent`
6. 有资格响应的玩家收到 `ActionWindowEvent`
7. 玩家发送 `ClaimActionRequest` 或 `PassActionRequest`
8. 如果有人 `HU`，广播 `SettlementEvent`
9. 结算后当前实现会继续广播 `RoomDissolvedEvent`

### 请求

| 请求 | 说明 | 直接响应 | 主要依赖事件 |
| --- | --- | --- | --- |
| `DiscardTileRequest` | 当前轮玩家出牌 | 空成功响应 | `TileDiscardedEvent`、`ActionWindowEvent`、`SettlementEvent` |
| `ClaimActionRequest` | 对弃牌声明动作 | 空成功响应 | `SettlementEvent` 或新的 `ActionWindowEvent` |
| `PassActionRequest` | 显式放弃动作 | 空成功响应 | 新的 `ActionWindowEvent` 或 `SettlementEvent` |
| `ReconnectSnapshotRequest` | 重连后恢复房间和对局快照 | `ReconnectSnapshotResponse` | 无 |

### 事件

| 事件 | 说明 |
| --- | --- |
| `MatchStartedEvent` | 对局开始，带当前用户视角的 `MatchSnapshot` |
| `TileDiscardedEvent` | 广播某个玩家刚打出的牌 |
| `ActionWindowEvent` | 当前用户此刻允许执行的动作集合 |
| `SettlementEvent` | 本局最小结算结果 |

### 关键规则

#### 1. action_id 必须原样回传

客户端只能使用服务端下发的：

- `MatchSnapshot.available_actions[].action_id`
- `ActionWindowEvent.options[].action_id`

不能自己生成。

#### 2. 游戏动作的权威来源

当前某个用户是否可以操作，只看：

- `MatchSnapshot.available_actions`
- `ActionWindowEvent.options`

前端不要自行推导。

#### 3. 当前支持的动作

- 出牌：`ACTION_TYPE_DISCARD`
- 胡牌：`ACTION_TYPE_HU`
- 放弃：`ACTION_TYPE_PASS`

#### 4. 当前不支持的动作

- `ACTION_TYPE_CHI`
- `ACTION_TYPE_PENG`
- `ACTION_TYPE_GANG`

如果前端发送这些动作，当前实现会返回 `ERROR_CODE_INVALID_ACTION`。

#### 5. 响应窗口是按用户裁剪的

`ActionWindowEvent` 只会推给当前有操作权的用户。  
没有操作权的用户，不一定会收到这条事件。

#### 6. 超时行为

当前运行时支持超时推进：

- 当前轮超时会自动出牌
- 响应窗口超时会自动按 `PASS` 处理

所以前端要允许“用户什么都没点，局面也继续前进”。

#### 7. 当前局结束后的房间行为

当前实现里，最小结算后房间会被解散。  
也就是说，前端在收到 `SettlementEvent` 之后，还要准备接收 `RoomDissolvedEvent`。

---

## 8.5 History

### 请求

| 请求 | 说明 | 直接响应 |
| --- | --- | --- |
| `ListMatchHistoryRequest` | 查战绩列表 | `ListMatchHistoryResponse` |
| `GetMatchDetailRequest` | 查单局事件链详情 | `GetMatchDetailResponse` |

### 关键字段

`MatchHistoryItem`：

- `match_id`
- `room_id`
- `started_at_ms`
- `ended_at_ms`
- `score_delta`
- `final_score`
- `rank`

`MatchEventView`：

- `seq`
- `event_type`
- `payload_json`
- `created_at_ms`

### 前端注意

- `payload_json` 是调试友好的事件明细，适合做战绩详情页或开发工具页
- 它不是给客户端重新驱动实时状态机用的

---

## 9. 推荐前端流程

## 9.1 冷启动登录

1. 建立 `/ws` 连接
2. 发送 `LoginRequest`
3. 保存 `session_token`
4. 进入大厅页
5. 发送 `ListRoomsRequest`

## 9.2 带 token 恢复登录

1. 建立 `/ws` 连接
2. 发送 `AuthenticateSessionRequest`
3. 成功后进入大厅页或重连恢复逻辑

## 9.3 正常组局

1. 房主发送 `CreateRoomRequest`
2. 其他玩家发送 `JoinRoomRequest` 或接受邀请
3. 所有人发送 `ReadyRequest`
4. 满员且全员准备后等待 `MatchStartedEvent`

## 9.4 当前轮出牌

1. 从 `MatchStartedEvent.match_snapshot.available_actions` 或 `MatchSnapshot.available_actions` 里取出 `DISCARD`
2. 发送 `DiscardTileRequest`
3. 等待：
   - `TileDiscardedEvent`
   - 后续 `ActionWindowEvent`

## 9.5 响应窗口

1. 收到 `ActionWindowEvent`
2. 渲染 `options`
3. 用户选择：
   - `ClaimActionRequest`
   - `PassActionRequest`
4. 再等待服务端事件驱动 UI 刷新

## 9.6 断线重连

1. 新建 WebSocket 连接
2. 发送 `AuthenticateSessionRequest`
3. 发送 `ReconnectSnapshotRequest`
4. 用返回的：
   - `room_snapshot`
   - `match_snapshot`
   恢复页面状态

`ReconnectSnapshotRequest.room_id` 可以为空。  
如果服务端还保存着该用户最近一次所在房间路由，就会自动恢复该房间。

---

## 10. 前端状态管理建议

建议把前端状态拆成三层：

### 10.1 连接层

- socket 是否已连接
- 当前 `seq`
- 最近错误

### 10.2 会话层

- 当前用户
- `session_token`
- `expires_at_ms`
- 是否已鉴权

### 10.3 业务层

- 大厅房间列表
- 当前房间 `RoomSnapshot`
- 当前对局 `MatchSnapshot`
- 当前动作窗口 `ActionOption[]`
- 战绩列表
- 战绩详情事件链

推荐原则：

- 房间页以 `RoomSnapshot` 为主
- 对局页以 `MatchSnapshot` 和 `ActionWindowEvent.options` 为主
- 游戏动作提交后不要本地强行演算结果，优先等待服务端事件

---

## 11. 当前前端最容易踩坑的点

### 11.1 不要自己推断谁能操作

当前谁可以点击按钮，只看服务端下发的动作集合：

- `available_actions`
- `options`

### 11.2 不要复用过期 action_id

任何旧的 `action_id` 都可能立刻失效。  
如果界面切换慢、重连、或局面被别人推进，继续发送旧 `action_id` 会得到：

- `ERROR_CODE_INVALID_ACTION`

### 11.3 不要把空成功响应当成 UI 刷新依据

尤其是：

- `DiscardTileRequest`
- `ClaimActionRequest`
- `PassActionRequest`

真正刷新仍要等事件。

### 11.4 结算后还会收到房间解散事件

当前最小闭环里，一局结算完成后房间会解散。  
所以前端要准备好：

1. 先弹结算
2. 再退出房间或回大厅

---

## 12. 建议前端直接依赖的 proto 文件

前端如果要自己生成类型，建议直接基于以下文件：

- `proto/common.proto`
- `proto/ws_envelope.proto`
- `proto/auth.proto`
- `proto/lobby.proto`
- `proto/room.proto`
- `proto/game.proto`
- `proto/history.proto`

最关键的总线入口是：

- `ClientEnvelope`
- `ServerEnvelope`

---

## 13. 一句话总结

对前端来说，这套协议可以理解为：

> 一条 WebSocket，所有请求都走 `ClientEnvelope`，所有响应和推送都走 `ServerEnvelope`；  
> 房间页靠 `RoomSnapshot` 刷新，对局页靠 `MatchSnapshot + ActionWindowEvent` 驱动；  
> 当前对局只稳定支持 `DISCARD / PASS / HU`，并且游戏动作成功后要以服务端事件为准。
