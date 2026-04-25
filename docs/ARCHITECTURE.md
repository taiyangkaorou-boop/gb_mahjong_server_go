
---

## 文件：`/docs/ARCHITECTURE.md`

```md
# ARCHITECTURE.md

# 国标麻将后端 V1 架构设计文档

---

## 1. 文档目标

本文档用于明确国标麻将后端 V1 的总体架构设计，指导：

- 项目负责人进行技术决策
- 开发者按统一边界协作
- Codex / 多 Agent 并行开发
- 后续测试、重构与演进

本文档关注的是**后端 V1**，目标是：

1. 可运行
2. 可测试
3. 可调试
4. 职责清晰
5. 易于扩展

---

## 2. 架构结论

### 2.1 技术选型

- 后端语言：**Go**
- 客户端实时协议：**WebSocket + Protobuf**
- 主数据库：**PostgreSQL**
- 缓存 / 在线态 / 路由辅助：**Redis**
- 规则计算：**GB-Mahjong（C++）**
- 规则接入：**薄 C ABI Wrapper + cgo**
- 架构风格：**模块化单体（Modular Monolith）**
- 并发模型：**Room Actor**

### 2.2 核心原则

> 单体部署，微服务边界。  
> 核心状态串行化，测试优先。

也就是说：

- 部署形态先是一个服务
- 代码必须模块化
- 模块边界清晰
- 房间与对局状态必须串行处理
- 不在 V1 过早引入分布式复杂度

---

## 3. 为什么 V1 不做微服务部署

这里不是否定微服务思想，而是明确 V1 的工程策略。

### 3.1 原因

1. 当前需求仍在演进，过早拆服务会放大 API 和联调成本
2. 麻将房间与对局是强状态、强顺序、强一致场景
3. 上游规则库是 C++，先以内嵌方式接入复杂度最低
4. V1 优先级是：
   - 正确性
   - 测试能力
   - 调试能力
   - 开发速度
5. 不希望先处理：
   - 服务发现
   - RPC 超时链路
   - MQ 幂等
   - 分布式事务
   - 多服务日志追踪

### 3.2 正确表达

> V1 采用单体部署，但保留微服务边界。

即：

- 运行时是一个服务
- 代码结构上是多个职责清晰的模块
- 未来如有需要，可按边界拆分

---

## 4. 总体架构

### 4.1 分层架构

```text
客户端
  |
  v
WebSocket + Protobuf
  |
  v
Adapter Layer
  - ws
  - rules bridge
  |
  v
Application / Domain Layer
  - auth
  - lobby
  - room
  - game
  - history
  - rules
  |
  v
Infrastructure Layer
  - postgres
  - redis
  - config / log / clock / idgen

---


## 补充：V1 已冻结的产品与工程决策

以下决策在 V1 中视为默认冻结，除非项目负责人明确修改，否则实现、协议、数据库、测试都必须按此执行。

| 决策项 | V1 冻结值 | 说明 |
|---|---|---|
| 一房几局 | 一房一局 | 先简化房间生命周期与结算逻辑，后续通过 `rounds_limit` 扩展 |
| 是否允许中途加入 | 不允许 | 避免对局中同步状态、手牌可见性和补位复杂度 |
| 邀请是否必须在线 | 必须在线 | 简化邀请实时通知与过期处理 |
| 是否支持房主踢人 | V1 不支持 | 降低房间治理复杂度，避免准备/开局中边界冲突 |
| 是否支持公开房 | 支持公开/私有，默认私有 | 兼顾大厅与好友房，但默认走更简单路径 |
| 是否保留房间码直入 | 保留 | 便于好友组局和测试 |
| 重连保活时长 | 120 秒 | 在该窗口内允许玩家恢复到原房间与对局上下文 |
| 当前玩家出牌超时 | 15 秒 | 超时后系统自动打出“最新摸到的牌” |
| 其他玩家响应超时 | 8 秒 | 超时视为 Pass |
| 房间空闲自动关闭 | 10 分钟 | 减少僵尸房间 |
| V1 规则版本字符串 | `gb1998-online-v1` | 统一用于房间配置、协议字段、日志和数据库 |
| Proto 生成目录 | `/gen/proto` | 避免污染源目录，便于 Go 导入 |




## 启动装配与依赖注入

### 目标

启动阶段需要解决以下问题：

1. 按正确顺序初始化基础设施与业务模块
2. 明确依赖注入边界，避免模块互相乱依赖
3. 保证服务启动后具备最小可用能力
4. 为测试环境、开发环境、集成环境保留替换点

---

### 启动装配顺序

服务启动应按以下顺序进行：

1. 加载配置
2. 初始化结构化日志
3. 初始化基础技术组件
   - `clock`
   - `idgen`
   - `shutdown manager`
4. 初始化 PostgreSQL
5. 初始化 Redis
6. 初始化 Repository 层
7. 初始化规则引擎
   - 服务默认：`GBMahjongRuleEngine`
   - 测试替身：`MockRuleEngine`
8. 初始化各业务模块
   - `auth`
   - `lobby`
   - `room`
   - `game`
   - `history`
   - `rules`
9. 初始化 `RoomActorManager`
10. 初始化 `WebSocket Gateway`
11. 初始化 HTTP/WS Server
12. 注册优雅停机逻辑
13. 启动监听

---

### 启动装配图

```text
main
  -> config
  -> log
  -> clock / idgen
  -> postgres
  -> redis
  -> repositories
  -> rule engine
  -> auth module
  -> lobby module
  -> room module
  -> game module
  -> history module
  -> room actor manager
  -> ws gateway
  -> server


```md
## 启动装配与依赖注入

### 目标

启动阶段需要解决以下问题：

1. 按正确顺序初始化基础设施与业务模块
2. 明确依赖注入边界，避免模块互相乱依赖
3. 保证服务启动后具备最小可用能力
4. 为测试环境、开发环境、集成环境保留替换点

---

### 启动装配顺序

服务启动应按以下顺序进行：

1. 加载配置
2. 初始化结构化日志
3. 初始化基础技术组件
   - `clock`
   - `idgen`
   - `shutdown manager`
4. 初始化 PostgreSQL
5. 初始化 Redis
6. 初始化 Repository 层
7. 初始化规则引擎
   - 服务默认：`GBMahjongRuleEngine`
   - 测试替身：`MockRuleEngine`
8. 初始化各业务模块
   - `auth`
   - `lobby`
   - `room`
   - `game`
   - `history`
   - `rules`
9. 初始化 `RoomActorManager`
10. 初始化 `WebSocket Gateway`
11. 初始化 HTTP/WS Server
12. 注册优雅停机逻辑
13. 启动监听

---

### 启动装配图

```text
main
  -> config
  -> log
  -> clock / idgen
  -> postgres
  -> redis
  -> repositories
  -> rule engine
  -> auth module
  -> lobby module
  -> room module
  -> game module
  -> history module
  -> room actor manager
  -> ws gateway
  -> server
```

---

### 建议的初始化职责划分

#### `cmd/server/main.go`

职责：

- 读取配置
- 创建根 `context`
- 调用 app 层进行装配
- 启动 server
- 监听退出信号

不负责：

- 具体业务初始化细节
- 复杂依赖手工拼接逻辑
- 业务模块内部实现

#### `internal/app`

职责：

- 统一装配所有模块
- 管理依赖注入
- 暴露 `BuildApp()` / `Run()` 之类的入口
- 管理优雅停机顺序

不负责：

- 具体业务逻辑实现

---

### 优雅停机顺序

建议按以下顺序执行：

1. 停止接收新的 HTTP/WS 连接
2. 停止接收新的业务请求
3. 通知 `RoomActorManager` 不再创建新 Actor
4. 等待活跃 Actor 完成关键收尾逻辑
5. 刷新关键持久化任务
6. 关闭 Redis
7. 关闭 PostgreSQL
8. 退出进程

---

### V1 启动与停机约束

- V1 不要求支持“进程异常退出后自动恢复活跃对局”
- V1 只要求：
  - 正常启动可用
  - 优雅停机不产生严重数据损坏
  - 结算类关键路径优先保证落库

---

## 模块依赖方向

### 总体依赖原则

模块依赖必须保持单向：

```text
adapter -> application/domain -> port(interface) -> infra
```

这意味着：

- 上层可以依赖下层接口
- 下层不能反向依赖上层业务实现
- 业务模块不能直接依赖外部技术细节

---

### 禁止的依赖方式

以下依赖关系禁止出现：

- `game` 直接依赖 ws handler
- `room` 直接依赖 protobuf DTO 作为核心领域模型
- `auth` 直接依赖 Redis client 细节作为业务逻辑一部分
- `game` 直接依赖 C++ 类型
- `history` 直接改动活跃房间状态
- repository 内承载业务状态机逻辑

---

### 建议的模块依赖关系

#### auth

依赖：

- `users repository`
- `user_sessions repository`
- `password hasher`
- `session manager`
- `clock`

#### lobby

依赖：

- `rooms query repository`
- `room_invites repository`
- `presence service`
- `user summary query`

#### room

依赖：

- `rooms repository`
- `room_members repository`
- `room_invites repository`
- `RoomActorManager`
- `clock`
- `idgen`

#### game

依赖：

- `RuleEngine interface`
- `clock`
- `idgen`
- `event sink interface`

#### rules

依赖：

- `GBMahjong adapter`
- `tile converter`
- `rule context mapper`

#### history

依赖：

- `matches repository`
- `match_events repository`
- `match_results repository`

#### ws adapter

依赖：

- `auth application service`
- `lobby application service`
- `room application service`
- `history application service`
- `request mapper`
- `event mapper`

---

### 模块间职责边界

#### `room` 和 `game`

- `room` 负责房间生命周期：
  - 创建
  - 加入
  - 离开
  - 准备
  - 解散
  - Actor 路由
- `game` 负责对局状态机：
  - 开局
  - 发牌
  - 轮转
  - 出牌
  - 吃碰杠胡流程
  - 结算

#### `game` 和 `rules`

- `game` 负责业务编排
- `rules` 负责规则计算适配
- `rules` 不拥有房间与对局流程控制权

#### `ws` 和业务模块

- `ws` 负责连接、编解码、请求转发、消息推送
- `ws` 不负责核心业务决策
- 所有核心业务判断必须进入对应模块处理

---

## Room Actor 生命周期

### 设计目标

Room Actor 是房间和对局实时状态的唯一修改入口，用于保证：

- 严格顺序
- 单写者原则
- 简化并发控制
- 提升可测试性与可回放性

---

### Actor 生命周期状态

建议定义如下状态：

- `ACTOR_STATE_NEW`
- `ACTOR_STATE_STARTING`
- `ACTOR_STATE_RUNNING`
- `ACTOR_STATE_IDLE`
- `ACTOR_STATE_CLOSING`
- `ACTOR_STATE_STOPPED`

---

### 生命周期说明

#### `ACTOR_STATE_NEW`

- Actor 已创建，但尚未启动事件循环
- 仅允许做依赖绑定和初始状态准备

#### `ACTOR_STATE_STARTING`

- 正在启动 mailbox、timer、广播器、事件 sink
- 完成后进入 `RUNNING`

#### `ACTOR_STATE_RUNNING`

- 正常处理 Command
- 独占房间和对局状态
- 允许接收：
  - 玩家操作命令
  - 定时器命令
  - 重连命令
  - 房间管理命令

#### `ACTOR_STATE_IDLE`

- 房间暂时无新消息，但 Actor 仍存活
- 可周期性刷新 Redis 活跃路由
- 若满足回收条件，可进入 `CLOSING`

#### `ACTOR_STATE_CLOSING`

- 停止接收新命令
- 处理剩余命令或丢弃非关键命令
- 刷新必要持久化
- 清理 Redis 路由信息

#### `ACTOR_STATE_STOPPED`

- Actor 完全退出
- 不再拥有该房间状态
- 必须从 `RoomActorManager` 中移除

---

### 创建时机

以下情况可以创建 Room Actor：

1. 创建房间成功后立即创建
2. 用户加入一个已有活跃房间，但 Actor 尚未加载时创建
3. 用户重连到活跃房间，而 Actor 尚未创建时创建

---

### 销毁时机

以下情况可以销毁 Room Actor：

1. 房间已关闭
2. 房间为空且超过空闲超时
3. 服务优雅停机
4. 一房一局结束后，房间进入最终关闭状态

---

### 回收规则

#### 可以回收

- 房间状态为 `ROOM_CLOSED`
- 房间无人且状态为 `ROOM_WAITING`
- 空闲超过 10 分钟

#### 不应回收

- 房间仍在 `ROOM_PLAYING`
- 有未完成关键持久化任务
- 有未完成的结算流程
- 有未过期的重连窗口且对局仍在进行中

---

### Actor 内部建议组件

- `mailbox`：命令输入队列
- `state`：房间状态
- `match_state`：对局状态
- `timers`：超时与自动动作
- `broadcaster`：向房间内玩家广播消息
- `event_sink`：写事件日志与结果
- `snapshot_builder`：生成重连快照
- `metrics`：记录处理耗时与命令计数

---

### Actor 处理原则

- 一个 Actor 只有一个串行处理循环
- 房间状态只能由 Actor 修改
- 外部模块不得直接持有可写房间状态引用
- 所有外部操作必须转为 Command 投递

---

## 事件落库链路

### 目标

事件落库设计需要同时兼顾：

- 实时性
- 一致性
- 调试能力
- 战绩可查询
- 结算安全

---

### 事件分类

建议按重要程度将事件分为两类：

#### 非关键事件

例如：

- 玩家加入房间
- 玩家离开房间
- 玩家准备
- 出牌
- Pass
- 响应窗口打开
- 普通状态广播

推荐处理方式：

1. 先在内存中提交新状态
2. 生成领域事件
3. 向客户端广播
4. 异步写事件日志

#### 关键事件

例如：

- 房间创建
- 对局开始
- 结算生成
- 对局结束
- 房间关闭

推荐处理方式：

1. 先计算新状态和待持久化数据
2. 同步写 PostgreSQL
3. 持久化成功后再提交内存状态
4. 广播最终事件
5. 异步写扩展日志

---

### 推荐落库链路

```text
Client Request
  -> WS Gateway
  -> Command
  -> Room Actor
  -> 状态计算
  -> 判断是否关键事件
     -> 非关键：提交内存 -> 广播 -> 异步写 event log
     -> 关键：同步写数据库 -> 提交内存 -> 广播 -> 异步补充日志
```

---

### 关键持久化对象

以下对象必须优先保证一致性：

- `rooms`
- `room_members`
- `matches`
- `match_players`
- `match_results`
- 关键 `match_events`

---

### 事件落库拆分建议

#### 事件日志表

用于：

- 调试
- 回放索引
- 问题定位
- 客户端状态追溯

建议写入：

- `match_id`
- `seq`
- `event_type`
- `actor_user_id`
- `payload_json`
- `created_at`

#### 结算结果表

用于：

- 战绩查询
- 最终结果展示
- 统计汇总

建议写入：

- `match_id`
- `user_id`
- `seat_no`
- `score_delta`
- `final_score`
- `rank`

---

### 一致性策略

#### 活跃状态

- 以内存 Actor 状态为准

#### 历史查询

- 以 PostgreSQL 为准

#### 过程事件

- 允许异步稍后落库

#### 结算和结束

- 必须优先保证数据库一致

---

### 失败处理建议

#### 非关键事件异步落库失败

- 记录错误日志
- 重试或进入补偿队列
- 不回滚已广播的普通过程事件

#### 关键事件同步落库失败

- 不提交最终状态
- 不广播最终成功事件
- 返回错误或进入安全降级路径

---

## 断线重连时序

### 设计目标

断线重连需要解决：

- 玩家短时网络断开后恢复会话
- 恢复房间上下文
- 恢复当前对局可见状态
- 恢复当前操作窗口
- 防止重复连接导致状态错乱

---

### 断线流程

```mermaid
sequenceDiagram
    participant C as 客户端
    participant WS as WS Gateway
    participant RA as Room Actor
    participant R as Redis

    C --x WS: 连接断开
    WS->>R: 删除/刷新 conn:user:{user_id}
    WS->>R: 更新 presence:user:{user_id}=offline
    WS->>RA: PlayerDisconnectedCommand
    RA->>RA: 成员状态 -> MEMBER_DISCONNECTED
    RA->>R: 写 reconnect:user:{user_id}
```

---

### 重连流程

```mermaid
sequenceDiagram
    participant C as 客户端
    participant WS as WS Gateway
    participant A as Auth
    participant R as Redis
    participant RA as Room Actor

    C->>WS: 建立新连接 + session token
    WS->>A: 校验 session
    A-->>WS: user_id
    WS->>R: 查询 room:user:{user_id}
    alt 无活跃房间
        WS-->>C: 普通连接成功
    else 有活跃房间
        WS->>RA: ReconnectCommand
        RA->>RA: 构造 RoomSnapshot + MatchSnapshot
        RA-->>WS: ReconnectSnapshotResponse
        WS->>R: 更新 conn:user:{user_id}
        WS->>R: 删除 reconnect:user:{user_id}
        WS-->>C: 下发重连快照
    end
```

---

### 重连恢复内容

`ReconnectSnapshotResponse` 至少应包含：

- 房间快照
- 对局快照
- 该玩家自己的当前手牌
- 当前轮到谁
- 当前可执行动作窗口（若存在）
- 最近若干条公共事件（可选）

---

### V1 恢复原则

- 重连窗口：120 秒
- 断线期间不自动踢出房间
- 当前玩家超时后允许自动出牌
- 其他玩家响应超时视为 Pass
- 同一用户的新连接建立成功后，旧连接必须失效或被替换

---

### 重连与连接替换规则

当同一用户建立新连接时：

1. 新连接通过鉴权
2. 服务端将其标记为当前有效连接
3. 旧连接若仍存在，应主动关闭或标记为无效
4. 所有后续推送只发送到最新连接

这样可避免：

- 双连接同时收消息
- 重复提交请求
- 客户端状态错乱

---

### 边界场景约束

#### 情况 1：用户断线后房间已结束

- 重连时不恢复对局，只返回房间/对局已结束状态
- 客户端应转为查看结算结果

#### 情况 2：用户断线后已超过保活窗口

- 不恢复对局上下文
- 按普通连接处理
- 可返回“重连已过期”错误码或普通大厅状态

#### 情况 3：用户重复多次快速重连

- 以最后一次成功鉴权的连接为准
- 旧连接全部失效

---

## 架构约束总结

本项目 V1 的架构实现必须满足以下约束：

1. 启动顺序必须清晰，依赖注入必须单向
2. `RoomActor` 是房间与对局状态的唯一写入口
3. 关键结算路径优先保证数据库一致
4. 普通过程事件允许异步落库
5. 断线重连优先恢复当前快照，而不是完整事件补偿
6. 所有模块都必须为单元测试和集成测试保留替换点
```

如果你愿意，我下一条可以继续用同样方式，补 `docs/PROTO_DESIGN.md`。
