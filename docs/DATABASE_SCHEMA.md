
---

## 文件：`/docs/DATABASE_SCHEMA.md`

```md
# DATABASE_SCHEMA.md

# 国标麻将后端 V1 数据库设计文档

---

## 1. 文档目标

本文档用于定义国标麻将后端 V1 的数据存储设计，包括：

- PostgreSQL 表结构建议
- 主键、外键、唯一约束
- 索引设计
- Redis Key 设计
- 数据归属与一致性原则

---

## 2. 数据存储总原则

### 2.1 PostgreSQL 是持久化主库

PostgreSQL 保存：

- 用户
- 会话
- 房间元数据
- 房间成员
- 邀请
- 对局元数据
- 对局事件
- 结算结果
- 战绩查询所需数据

### 2.2 Redis 是辅助存储

Redis 保存：

- 在线状态
- 用户连接映射
- 用户当前房间映射
- 活跃房间路由辅助
- 幂等请求短期缓存
- 重连短期辅助信息

### 2.3 活跃房间状态以内存为权威

活跃房间和对局状态由 Room Actor 在内存中持有。

因此权威性顺序为：

1. **活跃房间实时状态**：Actor 内存
2. **历史与最终结果**：PostgreSQL
3. **辅助状态**：Redis

---

## 3. ID 与时间字段约定

### 3.1 主键建议

V1 建议采用：

- 数据库内部主键：`BIGSERIAL` / `BIGINT`
- 对外展示的人类输入 ID：
  - 房间使用 `room_code`
  - 其余场景可直接使用 `int64`

### 3.2 时间字段

统一使用：

- `TIMESTAMPTZ`

常见字段：

- `created_at`
- `updated_at`
- `started_at`
- `ended_at`
- `expired_at`
- `revoked_at`
- `last_seen_at`

### 3.3 JSON 扩展字段

建议仅在以下场景使用 `JSONB`：

- 事件 payload
- 扩展配置
- 调试快照

不要把核心关系字段全部塞进 JSONB。

---

## 4. PostgreSQL 表设计

## 4.1 users

### 作用

保存用户基本信息。

### 建议字段

| 字段 | 类型 | 约束 | 说明 |
|---|---|---|---|
| id | BIGSERIAL | PK | 用户 ID |
| username | VARCHAR(64) | NOT NULL, UNIQUE | 用户名 |
| password_hash | VARCHAR(255) | NOT NULL | 密码哈希 |
| status | VARCHAR(32) | NOT NULL | 用户状态，如 ACTIVE |
| created_at | TIMESTAMPTZ | NOT NULL | 创建时间 |
| updated_at | TIMESTAMPTZ | NOT NULL | 更新时间 |

### 索引建议

- `UNIQUE (username)`

---

## 4.2 user_sessions

### 作用

保存用户登录会话。V1 推荐使用不透明 session token。

### 建议字段

| 字段 | 类型 | 约束 | 说明 |
|---|---|---|---|
| id | BIGSERIAL | PK | 会话记录 ID |
| user_id | BIGINT | NOT NULL, FK -> users(id) | 用户 ID |
| token_hash | VARCHAR(128) | NOT NULL, UNIQUE | token 哈希 |
| status | VARCHAR(32) | NOT NULL | ACTIVE / REVOKED / EXPIRED |
| client_ip | INET | NULL | 客户端 IP |
| user_agent | TEXT | NULL | 客户端信息 |
| expired_at | TIMESTAMPTZ | NOT NULL | 过期时间 |
| last_seen_at | TIMESTAMPTZ | NULL | 最近使用时间 |
| created_at | TIMESTAMPTZ | NOT NULL | 创建时间 |
| revoked_at | TIMESTAMPTZ | NULL | 撤销时间 |

### 索引建议

- `UNIQUE (token_hash)`
- `INDEX (user_id, status)`
- `INDEX (expired_at)`

---

## 4.3 rooms

### 作用

保存房间基础信息和配置。

### 建议字段

| 字段 | 类型 | 约束 | 说明 |
|---|---|---|---|
| id | BIGSERIAL | PK | 房间 ID |
| room_code | VARCHAR(16) | NOT NULL, UNIQUE | 房间码 |
| owner_user_id | BIGINT | NOT NULL, FK -> users(id) | 房主 |
| state | VARCHAR(32) | NOT NULL | 房间状态 |
| is_public | BOOLEAN | NOT NULL DEFAULT FALSE | 是否公开 |
| max_players | INT | NOT NULL DEFAULT 4 | 最大人数 |
| rule_set | VARCHAR(64) | NOT NULL | 规则版本，如 gb1998-online-v1 |
| rounds_limit | INT | NOT NULL DEFAULT 1 | 一场几局 |
| allow_mid_join | BOOLEAN | NOT NULL DEFAULT FALSE | 是否允许中途加入 |
| current_match_id | BIGINT | NULL | 当前对局 ID |
| created_at | TIMESTAMPTZ | NOT NULL | 创建时间 |
| updated_at | TIMESTAMPTZ | NOT NULL | 更新时间 |
| closed_at | TIMESTAMPTZ | NULL | 关闭时间 |

### 索引建议

- `UNIQUE (room_code)`
- `INDEX (owner_user_id)`
- `INDEX (state, is_public)`
- `INDEX (created_at DESC)`

---

## 4.4 room_members

### 作用

保存房间成员及其座位、状态。

### 建议字段

| 字段 | 类型 | 约束 | 说明 |
|---|---|---|---|
| id | BIGSERIAL | PK | 主键 |
| room_id | BIGINT | NOT NULL, FK -> rooms(id) | 房间 ID |
| user_id | BIGINT | NOT NULL, FK -> users(id) | 用户 ID |
| seat_no | INT | NOT NULL | 座位号 1~4 |
| member_state | VARCHAR(32) | NOT NULL | JOINED / READY / PLAYING / DISCONNECTED / LEFT |
| is_owner | BOOLEAN | NOT NULL DEFAULT FALSE | 是否房主 |
| joined_at | TIMESTAMPTZ | NOT NULL | 加入时间 |
| left_at | TIMESTAMPTZ | NULL | 离开时间 |

### 约束建议

- `UNIQUE (room_id, user_id)`
- `UNIQUE (room_id, seat_no)`

### 索引建议

- `INDEX (user_id, member_state)`
- `INDEX (room_id, member_state)`

---

## 4.5 room_invites

### 作用

保存邀请记录。

### 建议字段

| 字段 | 类型 | 约束 | 说明 |
|---|---|---|---|
| id | BIGSERIAL | PK | 邀请 ID |
| room_id | BIGINT | NOT NULL, FK -> rooms(id) | 房间 ID |
| inviter_user_id | BIGINT | NOT NULL, FK -> users(id) | 邀请人 |
| invitee_user_id | BIGINT | NOT NULL, FK -> users(id) | 被邀请人 |
| status | VARCHAR(32) | NOT NULL | PENDING / ACCEPTED / REJECTED / EXPIRED / CANCELED |
| expired_at | TIMESTAMPTZ | NOT NULL | 过期时间 |
| handled_at | TIMESTAMPTZ | NULL | 处理时间 |
| created_at | TIMESTAMPTZ | NOT NULL | 创建时间 |

### 索引建议

- `INDEX (invitee_user_id, status, created_at DESC)`
- `INDEX (room_id, status)`
- `INDEX (expired_at)`

### 业务约束建议

V1 可在应用层限制：

- 同一房间对同一用户的待处理邀请不能重复发送

---

## 4.6 matches

### 作用

保存对局元数据。

### 建议字段

| 字段 | 类型 | 约束 | 说明 |
|---|---|---|---|
| id | BIGSERIAL | PK | 对局 ID |
| room_id | BIGINT | NOT NULL, FK -> rooms(id) | 房间 ID |
| round_no | INT | NOT NULL | 第几局 |
| state | VARCHAR(32) | NOT NULL | INIT / DEALING / WAIT_DISCARD / SETTLING / FINISHED |
| dealer_seat | INT | NOT NULL | 庄家座位 |
| started_at | TIMESTAMPTZ | NOT NULL | 开始时间 |
| ended_at | TIMESTAMPTZ | NULL | 结束时间 |

### 索引建议

- `INDEX (room_id, started_at DESC)`
- `INDEX (state)`
- `INDEX (ended_at DESC)`

---

## 4.7 match_players

### 作用

保存某局参与玩家与基础得分。

### 建议字段

| 字段 | 类型 | 约束 | 说明 |
|---|---|---|---|
| id | BIGSERIAL | PK | 主键 |
| match_id | BIGINT | NOT NULL, FK -> matches(id) | 对局 ID |
| user_id | BIGINT | NOT NULL, FK -> users(id) | 用户 ID |
| seat_no | INT | NOT NULL | 座位号 |
| initial_score | INT | NOT NULL DEFAULT 0 | 初始分 |
| final_score | INT | NULL | 最终分 |

### 约束建议

- `UNIQUE (match_id, user_id)`
- `UNIQUE (match_id, seat_no)`

### 索引建议

- `INDEX (user_id, match_id DESC)`

---

## 4.8 match_events

### 作用

保存对局事件流，用于调试、回放索引、审计。

### 建议字段

| 字段 | 类型 | 约束 | 说明 |
|---|---|---|---|
| id | BIGSERIAL | PK | 主键 |
| match_id | BIGINT | NOT NULL, FK -> matches(id) | 对局 ID |
| seq | BIGINT | NOT NULL | 事件序号 |
| event_type | VARCHAR(64) | NOT NULL | 事件类型 |
| actor_user_id | BIGINT | NULL, FK -> users(id) | 触发用户 |
| payload_json | JSONB | NOT NULL | 事件负载 |
| created_at | TIMESTAMPTZ | NOT NULL | 创建时间 |

### 约束建议

- `UNIQUE (match_id, seq)`

### 索引建议

- `INDEX (match_id, seq)`
- `INDEX (event_type)`
- `GIN (payload_json)`（可选，不必一开始就上）

### 说明

- V1 中 `payload_json` 可直接存事件 DTO 的 JSON 化结构
- 不建议一开始就设计复杂事件版本体系，但应预留 `event_type + payload_json` 组合能力

---

## 4.9 match_results

### 作用

保存某局结算结果。

### 建议字段

| 字段 | 类型 | 约束 | 说明 |
|---|---|---|---|
| id | BIGSERIAL | PK | 主键 |
| match_id | BIGINT | NOT NULL, FK -> matches(id) | 对局 ID |
| user_id | BIGINT | NOT NULL, FK -> users(id) | 用户 ID |
| seat_no | INT | NOT NULL | 座位号 |
| score_delta | INT | NOT NULL | 本局分数变化 |
| final_score | INT | NOT NULL | 本局后总分 |
| rank | INT | NULL | 名次 |
| result_summary | JSONB | NULL | 结算扩展信息 |

### 约束建议

- `UNIQUE (match_id, user_id)`

### 索引建议

- `INDEX (user_id, match_id DESC)`
- `INDEX (match_id)`

---

## 5. 关系说明

### 5.1 users -> user_sessions

- 一个用户可以有多个 session

### 5.2 rooms -> room_members

- 一个房间有多个成员
- 一个成员在一个房间里只有一个席位

### 5.3 rooms -> room_invites

- 一个房间可以发起多个邀请

### 5.4 rooms -> matches

- 一个房间可对应多局对局

### 5.5 matches -> match_players

- 一局有多个玩家

### 5.6 matches -> match_events

- 一局有多个事件

### 5.7 matches -> match_results

- 一局有多个结算记录

---

## 6. 状态字段建议

V1 可以优先使用 `VARCHAR(32)` 保存状态，而不是 PostgreSQL ENUM。

### 原因

- 可读性更好
- 调试方便
- 迁移更简单
- 对早期迭代更友好

### 代价

- 应用层需要保证状态字符串合法
- 后续可在迁移阶段收敛为 ENUM 或 SMALLINT

---

## 7. Redis Key 设计

## 7.1 设计原则

- Redis 只存短期、高频、可重建的数据
- key 命名要统一
- 值尽量简单
- 有 TTL 的 key 必须加 TTL

---

## 7.2 Key 列表建议

### 用户在线状态

```text
presence:user:{user_id}
















```md
## Redis 设计补充

### 设计目标

Redis 在本项目中不作为最终历史数据存储，而作为以下能力的辅助层：

- 在线状态管理
- WebSocket 连接映射
- 用户当前房间映射
- 活跃房间路由信息
- 幂等请求去重
- 断线重连短期缓存
- 邀请等高频短期数据加速查询（可选）

---

### 总体原则

1. Redis 只保存**短期、高频、可重建**的数据
2. PostgreSQL 才是持久化主库
3. Room Actor 内存状态才是活跃房间实时权威状态
4. Redis key 必须统一命名
5. 每个 key 必须明确：
   - value 结构
   - TTL
   - 写入方
   - 删除/刷新时机

---

## Redis Key 一览表

| Key | 值结构 | TTL | 写入方 | 用途 |
|---|---|---|---|---|
| `presence:user:{user_id}` | 在线状态 JSON | 70 秒 | ws gateway | 标记用户在线状态 |
| `conn:user:{user_id}` | 连接信息 JSON | 70 秒 | ws gateway | 标记用户当前连接 |
| `room:user:{user_id}` | 房间信息 JSON | 180 秒 | room actor / ws gateway | 标记用户当前所在房间 |
| `room:active:{room_id}` | 活跃房间路由 JSON | 180 秒 | actor manager | 标记房间 Actor 活跃路由 |
| `idem:user:{user_id}:{request_id}` | 幂等结果 JSON | 300 秒 | ws/app | 防止重复提交请求 |
| `reconnect:user:{user_id}` | 重连辅助 JSON | 120 秒 | room actor | 支持断线重连恢复 |
| `invite:pending:{invitee_user_id}` | pending 邀请集合 | 300 秒 | lobby | 可选，用于加速待处理邀请查询 |

---

## 在线态设计

### Key

```text
presence:user:{user_id}
```

### 推荐值结构

```json
{
  "online": true,
  "last_seen_at_ms": 1730000000000
}
```

### 字段说明

| 字段 | 类型 | 说明 |
|---|---|---|
| `online` | boolean | 当前是否在线 |
| `last_seen_at_ms` | int64 | 最近活跃时间戳（毫秒） |

### TTL

- `70 秒`

### 写入时机

- WebSocket 鉴权成功后
- 客户端心跳到达时
- 客户端任意有效请求到达时

### 删除/失效时机

- 连接正常关闭时主动删除
- 或等待 TTL 自动过期

### 设计说明

- 客户端建议每 `20 秒` 发送一次心跳
- 服务端收到心跳后刷新 `presence` 与 `conn`
- 即使断线未被即时检测，TTL 也能兜底清理状态

---

## 连接映射设计

### Key

```text
conn:user:{user_id}
```

### 推荐值结构

```json
{
  "node_id": "server-1",
  "conn_id": "conn-abc123",
  "connected_at_ms": 1730000000000
}
```

### 字段说明

| 字段 | 类型 | 说明 |
|---|---|---|
| `node_id` | string | 服务节点 ID，V1 单体下保留该字段 |
| `conn_id` | string | 当前连接 ID |
| `connected_at_ms` | int64 | 建立连接时间 |

### TTL

- `70 秒`

### 写入时机

- 用户通过 session/token 鉴权成功并建立 WebSocket 连接后

### 刷新时机

- 客户端心跳
- 任意有效请求

### 删除时机

- 连接关闭
- 新连接覆盖旧连接
- TTL 自动过期

### 设计说明

- 同一用户只允许一个“当前有效连接”
- 若用户重复连接，后到的连接覆盖前一个连接
- 后续推送只发送给当前 `conn:user:{user_id}` 指向的连接

---

## 用户所在房间映射

### Key

```text
room:user:{user_id}
```

### 推荐值结构

```json
{
  "room_id": 1001,
  "room_code": "A1B2C3",
  "updated_at_ms": 1730000000000
}
```

### 字段说明

| 字段 | 类型 | 说明 |
|---|---|---|
| `room_id` | int64 | 当前所在房间 ID |
| `room_code` | string | 当前所在房间码 |
| `updated_at_ms` | int64 | 最近更新时间 |

### TTL

- `180 秒`

### 写入时机

- 用户成功加入房间
- 用户创建房间成功并成为房主

### 刷新时机

- 房间内任意有效操作
- 心跳期间确认用户仍在房间中时

### 删除时机

- 用户离开房间
- 房间关闭
- 用户被房间逻辑移除
- TTL 自动过期

### 用途

- 重连时快速定位用户是否仍在活跃房间中
- 网关快速判断用户当前房间上下文

---

## 活跃房间路由设计

### Key

```text
room:active:{room_id}
```

### 推荐值结构

```json
{
  "node_id": "server-1",
  "actor_id": "room-1001",
  "updated_at_ms": 1730000000000
}
```

### 字段说明

| 字段 | 类型 | 说明 |
|---|---|---|
| `node_id` | string | 该房间 Actor 所在节点 |
| `actor_id` | string | 房间 Actor 标识 |
| `updated_at_ms` | int64 | 最近刷新时间 |

### TTL

- `180 秒`

### 写入时机

- Actor 启动后
- 房间进入活跃状态后

### 刷新时机

- Actor 周期性心跳，例如每 30 秒刷新一次

### 删除时机

- Actor 销毁时
- 房间关闭时
- TTL 自动过期

### 用途

- 标识某个房间当前存在活跃 Actor
- V1 单体部署下主要用于调试与未来扩展保留
- 若未来拆多节点，可直接用于路由定位

---

## 幂等 Key 设计

### Key

```text
idem:user:{user_id}:{request_id}
```

### 设计目标

用于避免客户端重复提交导致：

- 重复创建房间
- 重复 Ready
- 重复出牌
- 重复 ClaimAction
- 重复解散请求

---

### TTL

- `300 秒`

### 推荐值结构

#### 处理中状态

```json
{
  "status": "processing",
  "started_at_ms": 1730000000000
}
```

#### 已完成状态

```json
{
  "status": "done",
  "response_type": "CreateRoomResponse",
  "response_ref": {
    "room_id": 1001
  },
  "finished_at_ms": 1730000000000
}
```

### 字段说明

| 字段 | 类型 | 说明 |
|---|---|---|
| `status` | string | `processing` 或 `done` |
| `started_at_ms` | int64 | 开始处理时间 |
| `response_type` | string | 响应类型摘要 |
| `response_ref` | object | 结果引用摘要，如 room_id / match_id |
| `finished_at_ms` | int64 | 处理完成时间 |

---

### 使用策略

1. 客户端对所有会改状态的请求必须带唯一 `request_id`
2. 服务端收到请求后，优先尝试写入：
   - `SET key value NX EX ttl`
3. 如果写入成功：
   - 表示该请求第一次处理，进入正常流程
4. 如果 key 已存在：
   - 若 `status=processing`，可返回“处理中”或冲突错误
   - 若 `status=done`，可返回已存在的结果摘要或视为幂等成功
5. 命令处理完成后，将 value 更新为 `done`

---

### 适用请求

建议以下请求必须做幂等：

- `CreateRoomRequest`
- `JoinRoomRequest`
- `ReadyRequest`
- `CancelReadyRequest`
- `DiscardTileRequest`
- `ClaimActionRequest`
- `PassActionRequest`
- `DissolveRoomRequest`

---

## 重连缓存设计

### Key

```text
reconnect:user:{user_id}
```

### 设计目标

用于在断线重连窗口内快速恢复：

- 所在房间
- 当前对局
- 用户断线时间
- 恢复资格

---

### 推荐值结构

```json
{
  "room_id": 1001,
  "room_code": "A1B2C3",
  "match_id": 2001,
  "disconnected_at_ms": 1730000000000,
  "expire_at_ms": 1730000120000
}
```

### 字段说明

| 字段 | 类型 | 说明 |
|---|---|---|
| `room_id` | int64 | 用户断线时所在房间 |
| `room_code` | string | 房间码 |
| `match_id` | int64 | 当前对局 ID |
| `disconnected_at_ms` | int64 | 断线时间 |
| `expire_at_ms` | int64 | 重连资格过期时间 |

### TTL

- `120 秒`

### 写入时机

- WebSocket 断线后
- room actor 确认用户原本处于活跃房间中时

### 删除时机

- 用户成功重连并恢复后
- 用户彻底离房后
- 房间关闭后
- TTL 自动过期

### 用途

- WebSocket Gateway 重连时快速判断是否进入“恢复房间上下文”流程
- 避免仅依赖数据库查询造成恢复链路过重

---

## 邀请缓存（可选）

### Key

```text
invite:pending:{invitee_user_id}
```

### 推荐结构

可以使用：

- `Set`：存 `invite_id`
- 或 `Sorted Set`：score 为 `expired_at_ms`

### TTL

- `300 秒`

### 写入时机

- 邀请创建成功后

### 删除时机

- 邀请接受
- 邀请拒绝
- 邀请过期
- TTL 自动过期

### 用途

- 加速某用户“当前待处理邀请”查询
- 不是权威数据来源
- 权威数据仍然在 PostgreSQL `room_invites`

---

## TTL 设计汇总

| Key | TTL | 说明 |
|---|---|---|
| `presence:user:{user_id}` | 70 秒 | 在线状态 |
| `conn:user:{user_id}` | 70 秒 | 当前连接 |
| `room:user:{user_id}` | 180 秒 | 当前房间映射 |
| `room:active:{room_id}` | 180 秒 | 活跃房间路由 |
| `idem:user:{user_id}:{request_id}` | 300 秒 | 幂等去重 |
| `reconnect:user:{user_id}` | 120 秒 | 重连恢复 |
| `invite:pending:{invitee_user_id}` | 300 秒 | 待处理邀请缓存 |

---

## Redis 与 PostgreSQL 的一致性原则

### 原则 1：活跃状态以内存 Actor 为准

- 房间状态
- 对局状态
- 当前轮次
- 当前操作窗口

这些都以 Room Actor 内存状态为最终权威。

---

### 原则 2：持久化历史以 PostgreSQL 为准

以下内容必须以 PostgreSQL 为准：

- 用户信息
- 会话信息
- 房间元数据
- 邀请历史
- 对局历史
- 结算结果
- 战绩查询结果

---

### 原则 3：Redis 仅做短期辅助缓存

Redis 中的数据可以丢失，也必须允许系统重建或退化查询。
因此：

- Redis 丢失不能导致最终历史错误
- Redis 丢失后，应仍能通过 PostgreSQL + Actor 恢复核心能力

---

### 原则 4：Redis 与 PostgreSQL 短暂不一致时的处理

当 Redis 与 PostgreSQL 短暂不一致时，优先顺序为：

1. 活跃房间：以 Actor 内存为准
2. 历史查询：以 PostgreSQL 为准
3. Redis：视为辅助参考，不作为唯一依据

---

## 实现建议

### 建议封装 Redis Adapter

不要在业务模块中直接散落 Redis key 拼装逻辑。
建议统一封装：

- `PresenceStore`
- `ConnectionStore`
- `UserRoomStore`
- `ActiveRoomStore`
- `IdempotencyStore`
- `ReconnectStore`

### 原因

这样可以：

- 降低 key 拼接错误
- 统一 TTL 管理
- 统一序列化格式
- 更方便单元测试和集成测试

---

## 调试建议

建议在调试日志中打印以下 Redis 相关信息：

- 用户连接建立/替换日志
- 用户在线状态刷新日志
- 用户进房/离房房间映射日志
- 幂等 key 命中日志
- 重连缓存写入/清理日志

这样有助于排查：

- 用户明明在线却收不到消息
- 用户重连后进错房间
- 请求被重复处理
- 断线恢复失败
```
