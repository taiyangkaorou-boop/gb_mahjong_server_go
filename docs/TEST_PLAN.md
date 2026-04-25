
---

## 文件：`/docs/TEST_PLAN.md`

```md
# TEST_PLAN.md

# 国标麻将后端 V1 测试计划

---

## 1. 文档目标

本文档用于定义国标麻将后端 V1 的测试策略，保证：

- 关键业务逻辑可验证
- 模块边界可验证
- Room Actor 并发模型可验证
- 规则桥接可验证
- 整体主流程可跑通

V1 的测试目标不是“追求形式上的覆盖率”，而是：

> 让核心路径正确、边界清晰、回归可控。

---

## 2. 测试层级

本项目采用三层测试体系：

1. **单元测试**
2. **集成测试**
3. **端到端测试（E2E）**

必要时可补充：

4. **基准测试 / 压测**
5. **故障注入测试**

---

## 3. 测试总原则

### 3.1 原则

- 核心业务模块必须先有测试再扩展
- 能纯函数化的逻辑尽量纯函数化
- 能通过接口 Mock 的依赖尽量 Mock
- 能表驱动的场景尽量表驱动
- 核心错误分支必须被覆盖
- 新功能没有测试，不算完成

### 3.2 测试优先级

优先保障以下内容：

1. 房间和对局状态机
2. Room Actor 串行处理
3. 规则桥接
4. 注册 / 登录 / 鉴权
5. 邀请与入房
6. 断线重连
7. 战绩落库

---

## 4. 单元测试计划

## 4.1 auth 模块

必须覆盖：

- 注册成功
- 用户名重复注册失败
- 登录成功
- 密码错误失败
- session 生成成功
- session 过期校验失败
- 登出失效成功

建议测试文件：

- `auth_service_test.go`
- `password_hasher_test.go`
- `session_manager_test.go`

---

## 4.2 lobby 模块

必须覆盖：

- 房间列表分页
- 公开房过滤
- 邀请创建
- 邀请重复发送拦截
- 邀请过期逻辑
- 接受邀请合法性检查
- 拒绝邀请逻辑

建议测试文件：

- `lobby_service_test.go`
- `invite_service_test.go`

---

## 4.3 room 模块

必须覆盖：

- 创建房间成功
- 房间码唯一性处理
- 加入房间成功
- 房间满员失败
- 重复加入失败
- 离开房间成功
- 房主离开处理
- 准备 / 取消准备
- 解散房间权限校验

建议测试文件：

- `room_service_test.go`
- `room_rules_test.go`

---

## 4.4 game 模块

这是单元测试重点。

必须覆盖：

- 开局初始化
- 发牌
- 当前轮玩家判断
- 非当前玩家出牌失败
- 出牌后状态迁移
- 响应窗口打开
- Pass 行为
- 吃碰杠胡优先级
- 非法操作拒绝
- 结算触发
- 流局处理
- 事件应用是否可重建状态

建议测试文件：

- `game_state_machine_test.go`
- `action_priority_test.go`
- `settlement_orchestrator_test.go`
- `event_apply_test.go`

---

## 4.5 rules 模块

如果使用 MockRuleEngine，也要覆盖：

- 输入转换
- 输出转换
- 错误包装
- 规则异常映射

建议测试文件：

- `rule_engine_adapter_test.go`
- `tile_converter_test.go`

---

## 4.6 协议转换

必须覆盖：

- protobuf DTO -> 领域命令
- 领域事件 -> protobuf 事件
- 错误码映射
- 可见字段与私有字段隔离

建议测试文件：

- `request_mapper_test.go`
- `event_mapper_test.go`
- `error_mapper_test.go`

---

## 5. 集成测试计划

## 5.1 PostgreSQL Repository

必须覆盖：

- users 增删查改
- user_sessions 创建与失效
- rooms / room_members 写入查询
- room_invites 写入与状态更新
- matches / match_results 落库
- match_events 顺序写入

建议：

- 使用 `testcontainers-go` 或 `docker-compose`
- 每个测试独立 schema 或事务回滚

---

## 5.2 Redis Adapter

必须覆盖：

- 在线态写入 / 读取
- 用户连接映射
- 用户所在房间映射
- 幂等 key 设置与过期
- 重连辅助 key 生命周期

建议：

- 使用真实 Redis 容器
- 不要只测内存 fake

---

## 5.3 WebSocket 集成测试

必须覆盖：

- 建连
- token 鉴权
- 非法 token 拒绝
- 单请求单响应流程
- 房间内广播
- 断线后状态更新
- 重连后恢复连接

建议：

- 用测试客户端模拟 ws
- 校验 protobuf 编解码
- 校验广播范围是否正确

---

## 5.4 RuleEngine 桥接集成测试

这是高优先级测试。

必须覆盖：

- Go -> C Wrapper -> C++ 调用链
- JudgeHu
- CalcTing
- CountFan
- 非法输入处理
- C 层异常 / 内存释放问题

建议：

- 准备固定牌例集合
- 最少 10 组样例
- 样例需包含：
  - 可胡
  - 不可胡
  - 可听
  - 多番结果
  - 非法格式

---

## 6. E2E 测试计划

## 6.1 最小主流程 E2E

至少覆盖以下流程：

1. 注册 4 个用户
2. 登录 4 个用户
3. 其中一人创建房间
4. 邀请其余 3 人
5. 3 人接受邀请并加入
6. 4 人全部准备
7. 开始对局
8. 进行最小可运行出牌流程
9. 触发结算
10. 战绩写入成功
11. 查询战绩成功

---

## 6.2 断线重连 E2E

至少覆盖：

1. 用户进入游戏中
2. 某个用户断线
3. 服务端标记该用户 disconnected
4. 用户重新连接
5. 成功恢复房间与对局快照
6. 后续可继续参与游戏

---

## 6.3 非法操作 E2E

至少覆盖：

- 非当前玩家出牌
- 非房主解散房间
- 非房间成员发送操作
- 过期 action_id 继续提交
- 已离房用户尝试继续操作

---

## 7. Actor 并发测试

Room Actor 是系统核心，需要额外测试。

### 7.1 目标

验证：

- 同时到来的多个命令不会破坏状态
- 状态转移严格顺序执行
- 无外部 goroutine 直接修改状态

### 7.2 场景

必须覆盖：

- 多个玩家同时准备
- 多个玩家同时对同一张牌发起响应
- 同时发起离房和解散
- 断线与重连交叉发生
- 超时自动动作与人工动作同时发生

### 7.3 验证方式

检查：

- 事件顺序
- 最终状态
- 广播一致性
- 是否产生非法双重迁移

---

## 8. 测试数据与 Fixture

## 8.1 用户 Fixture

建议预置：

- 4 个标准测试用户
- 1 个额外旁观/邀请测试用户

## 8.2 房间 Fixture

建议预置：

- 空房间
- 2 人房间
- 满员房间
- 正在游戏中的房间

## 8.3 规则 Fixture

准备固定牌例数据集，例如：

- `fixtures/rules/judge_hu_cases.json`
- `fixtures/rules/calc_ting_cases.json`
- `fixtures/rules/count_fan_cases.json`

建议每个用例包含：

- 输入牌型
- 场景上下文
- 期望输出
- 备注说明

---

## 9. 测试工具建议

### 9.1 Go 测试工具

- `go test`
- 表驱动测试
- `testing` 标准库
- `httptest` / ws 客户端
- `testcontainers-go`

### 9.2 辅助工具

- Docker / docker-compose
- 覆盖率报告
- race detector

建议命令：

```bash
go test ./...
go test -race ./...
go test -cover ./...










```md
## 阶段性验收矩阵

### 设计目标

测试计划不仅要列出“测什么”，还需要明确：

1. 每个阶段的目标是什么
2. 每个阶段完成时必须交付什么
3. 每个阶段必须通过哪些测试
4. 哪些测试失败会阻塞继续开发或合并

---

### M0：项目骨架阶段

**目标：**
完成最小可编译、可启动、可测试的项目骨架。

**必须完成：**

- 目录结构初始化
- `go.mod`
- `cmd/server/main.go`
- `internal/app` 启动装配骨架
- `internal/platform/config`
- `internal/platform/log`
- `tests/integration`
- `tests/e2e`
- `Makefile`
- `docker-compose.yml`

**必须通过的测试/检查：**

- `go test ./...`
- 项目可编译
- 基础 lint / format 检查通过

**验收标准：**

- 项目能启动到“依赖未配置但主程序可运行”的程度
- 核心目录结构固定
- 后续模块可继续接入

---

### M1：协议与存储骨架阶段

**目标：**
完成 proto 初稿、生成链路、数据库迁移骨架和 repository 接口骨架。

**必须完成：**

- `proto/*.proto` 初稿
- Go 代码生成链路
- migration 初稿
- PostgreSQL / Redis repository 接口定义
- 错误码与 envelope 基础落地

**必须通过的测试/检查：**

- proto 可成功生成代码
- 生成代码可被项目正常 import
- migration 可在测试数据库中跑通
- repository 接口对应的基础编译测试通过

**验收标准：**

- 协议定义稳定到足以支撑 auth / room / game 开发
- 数据层接口不再频繁大改

---

### M2：认证与大厅阶段

**目标：**
完成 auth 与 lobby 最小可用功能。

**必须完成：**

- 注册
- 登录
- session token 校验
- 大厅房间列表
- 邀请基础流程

**必须通过的测试/检查：**

- auth 单元测试
- auth repository 集成测试
- lobby 单元测试
- 邀请基础流程测试

**验收标准：**

- 用户可以完成登录并获得有效 session
- 登录后可看到大厅房间列表
- 可向在线用户发邀请

---

### M3：房间与 Actor 阶段

**目标：**
完成房间生命周期与 Actor 管理。

**必须完成：**

- 创建房间
- 加入房间
- 离开房间
- Ready / CancelReady
- 解散房间
- `RoomActorManager`
- Room Actor 基础消息循环

**必须通过的测试/检查：**

- room 单元测试
- actor 并发测试
- ws 基础集成测试
- 房间主流程集成测试

**验收标准：**

- 一个房间只能有一个 Actor
- 多请求并发下房间状态不乱
- 房间状态流转可预测、可测试

---

### M4：对局状态机阶段

**目标：**
完成最小可运行麻将对局主流程。

**必须完成：**

- 开局
- 发牌
- 当前轮次控制
- 出牌
- 响应窗口
- Pass
- 最小结算编排
- `MockRuleEngine` 接入

**必须通过的测试/检查：**

- game 状态机单元测试
- action priority 测试
- 对局主流程集成测试
- 最小 E2E 测试

**验收标准：**

- 一桌四人可跑通最小对局流程
- 所有关键状态变化都有测试覆盖
- 未接真实 C++ 规则库时也可跑通主流程

---

### M5：规则桥接、重连、历史阶段

**目标：**
完成真实规则桥接、断线重连与历史查询。

**必须完成：**

- `GB-Mahjong` 薄 C ABI Wrapper
- cgo 接入
- `JudgeHu / CalcTing / CountFan`
- 断线重连
- 战绩查询
- 历史事件查询

**必须通过的测试/检查：**

- rules bridge 集成测试
- reconnect 集成测试
- reconnect E2E 测试
- history 集成测试

**验收标准：**

- C++ 规则链路稳定可调用
- 玩家断线后可在窗口期内恢复
- 对局结果可查询、可追溯

---

### 阶段验收矩阵汇总

| 阶段 | 目标 | 必须通过 |
|---|---|---|
| M0 | 骨架 | 编译、基础测试、lint |
| M1 | 协议与存储骨架 | proto 生成、migration 基础验证 |
| M2 | auth + lobby | auth/lobby 单元与集成测试 |
| M3 | room + actor | room 测试、actor 并发测试、ws 集成测试 |
| M4 | game + mock rules | game 单元测试、最小 E2E |
| M5 | rules + reconnect + history | cgo 规则集成测试、重连 E2E、history 集成测试 |

---

## CI 执行顺序

### 设计目标

CI 需要做到：

1. 尽早发现低成本错误
2. 将快速失败步骤放在前面
3. 将高成本测试放在后面
4. 为本地开发与远端 CI 保持一致的执行顺序

---

### 推荐执行顺序

#### 阶段 1：格式与静态检查

执行内容：

- `gofmt`
- `go vet`
- `golangci-lint`
- proto 生成漂移检查

目标：

- 尽早发现格式错误、明显语法问题、静态分析问题
- 尽早发现 proto 生成代码未更新问题

---

#### 阶段 2：快速单元测试

执行内容：

- `go test ./...`

要求：

- 默认使用 `MockRuleEngine`
- 不依赖 PostgreSQL / Redis / C++
- 运行时间应尽量短

目标：

- 快速验证业务逻辑和模块边界
- 保证 PR 反馈速度

---

#### 阶段 3：基础集成测试

执行内容：

- PostgreSQL repository 集成测试
- Redis adapter 集成测试
- ws 基础会话测试

目标：

- 验证基础设施边界
- 发现数据库 schema、连接、缓存和 ws 行为问题

---

#### 阶段 4：rules / cgo 集成测试

执行内容：

- 启用 `CGO_ENABLED=1`
- 编译 C++ wrapper
- 跑 `JudgeHu`
- 跑 `CalcTing`
- 跑 `CountFan`

目标：

- 验证 Go -> C -> C++ 整条链路
- 验证固定牌例结果稳定

---

#### 阶段 5：E2E 测试

执行内容：

- 4 用户注册/登录
- 创建房间
- 邀请 / 加入
- Ready / 开始
- 最小完整对局
- 结算落库
- 断线重连

目标：

- 验证完整主流程是否可用
- 验证跨模块协作是否正确

---

### 推荐分层执行策略

#### PR 默认必须执行

- 格式与静态检查
- 快速单元测试
- 基础集成测试

#### 主分支建议执行

- 所有 PR 检查项
- rules / cgo 集成测试

#### nightly / 发布前建议执行

- 全量 E2E
- race 检测
- 较长时间回归测试

---

### 推荐 CI 失败阻塞策略

#### 必须阻塞合并的失败

- `gofmt`
- `go vet`
- `golangci-lint`
- proto 生成漂移
- 单元测试
- PostgreSQL / Redis 基础集成测试

#### 可在早期阶段暂时设为非阻塞

- 全量 E2E
- 长时间 soak test
- 压测

> 但在发布候选阶段，上述测试也应收敛为阻塞项。

---

## cgo / rules 环境准备

### 设计目标

规则桥接测试是本项目特有高风险点，必须明确环境准备要求，避免出现：

- 本地能编译，CI 不能编译
- Go 能跑，cgo 不能链接
- C++ wrapper 与上游规则库版本不一致
- 测试环境缺少编译工具链

---

### 本地开发环境要求

至少需要：

- Go `1.22+`
- `CGO_ENABLED=1`
- `gcc`
- `g++`
- `make`
- `protoc`
- PostgreSQL
- Redis

---

### 仓库内目录要求

以下目录和文件必须存在：

- `third_party/GB-Mahjong`
- `internal/adapters/rules/gbmj`
- `tests/fixtures/rules/`

其中：

- `third_party/GB-Mahjong`：存放上游规则库
- `internal/adapters/rules/gbmj`：存放 wrapper 与 cgo glue
- `tests/fixtures/rules/`：存放固定牌例数据

---

### 构建要求

建议明确：

- 默认单元测试不依赖真实 C++ 规则库
- 真实规则桥接测试单独执行
- 开发环境和 CI 环境中都应明确开启：

```bash
CGO_ENABLED=1
```

---

### build tag 建议

为了区分普通测试与真实规则桥接测试，建议使用 build tag，例如：

- 默认：使用 `MockRuleEngine`
- 集成：使用 `-tags=gbmj`

这样做的好处是：

- 普通开发迭代更快
- 不会因为 C++ 环境缺失影响所有测试
- 可显式区分规则桥接问题与普通业务问题

---

### 规则测试样例要求

建议至少准备以下样例：

- 可胡
- 不可胡
- 可听
- 多番结果
- 非法输入
- 边界牌型

建议存放在：

```text
tests/fixtures/rules/
```

例如：

- `judge_hu_cases.json`
- `calc_ting_cases.json`
- `count_fan_cases.json`

---

### CI 环境建议

CI runner 建议明确准备：

- Linux 环境
- `g++`
- `make`
- `protoc`
- `CGO_ENABLED=1`

并确保：

- `third_party/GB-Mahjong` 已 checkout
- wrapper 可被正常编译
- 规则测试数据已同步到工作目录

---

## 失败定位约定

### 设计目标

测试失败后，不仅要知道“失败了”，还要能快速回答：

1. 哪个阶段失败
2. 哪条链路失败
3. 是协议问题、状态机问题、数据库问题，还是 cgo 问题
4. 失败时系统处于什么状态

---

### 通用日志要求

关键测试失败时，日志中应尽量包含以下字段：

- `request_id`
- `user_id`
- `room_id`
- `match_id`
- `seq`
- `action_id`

---

### Actor 测试失败时必须输出

- 输入命令序列
- 输出事件序列
- 最终房间快照
- 最终对局快照
- Actor 当前状态
- 若存在 timer，还应输出 timer 状态

这样有助于定位：

- 乱序
- 双重状态迁移
- 命令丢失
- 非法状态进入

---

### ws 测试失败时建议输出

- 原始 envelope 类型
- `request_id`
- `seq`
- protobuf decode 错误详情
- 当前连接用户 ID
- 当前连接 room_id（若有）

这样有助于定位：

- 编解码错误
- 请求/响应错配
- 广播范围错误
- 重连绑定错误

---

### rules / cgo 测试失败时必须输出

- 归一化后的规则输入
- wrapper 返回码
- 期望结果
- 实际结果
- C 层错误信息（如有）
- 规则库版本标识（建议打印）

这样有助于定位：

- 输入转换错误
- wrapper bug
- 内存/释放问题
- 上游规则库行为差异

---

### 数据库测试失败时建议输出

#### PostgreSQL

- 当前测试用例名
- 执行 SQL 或 repository 方法
- 关键参数
- 返回错误
- 当前 schema 或 transaction 信息

#### Redis

- key 名
- value 结构
- TTL
- 当前时间戳
- 实际读取结果

这样有助于定位：

- key 写错
- TTL 错误
- schema 不一致
- 事务行为错误

---

### E2E 测试失败时建议输出

- 4 个客户端的最后操作序列
- 当前房间快照
- 当前对局快照
- 最近 20 条公共事件
- 该 `match_id` 在数据库中的关键记录摘要

建议调试产物写入：

```text
/test_artifacts/
```

例如：

- `test_artifacts/room_1001_snapshot.json`
- `test_artifacts/match_2001_events.json`
- `test_artifacts/ws_trace_case_01.log`

---

### 最小失败定位模板

建议各类测试失败时至少满足以下输出模板：

```text
[TestCase]
name=xxx

[Context]
user_id=...
room_id=...
match_id=...
request_id=...
seq=...
action_id=...

[Expected]
...

[Actual]
...

[Snapshot]
...

[RecentEvents]
...
```

---

## 测试执行建议命令

建议至少提供以下命令：

### 基础单元测试

```bash
go test ./...
```

### race 检测

```bash
go test -race ./...
```

### 覆盖率

```bash
go test -cover ./...
```

### 集成测试

```bash
go test ./tests/integration/...
```

### E2E 测试

```bash
go test ./tests/e2e/...
```

### rules / cgo 集成测试

```bash
CGO_ENABLED=1 go test -tags=gbmj ./...
```

---

## 回归策略

### 每次模块变更后至少要回归

#### auth 改动后

- 注册
- 登录
- session 校验

#### lobby 改动后

- 大厅列表
- 邀请发送
- 邀请接受/拒绝

#### room 改动后

- 创建房间
- 加入房间
- 离开房间
- Ready / CancelReady
- 解散

#### game 改动后

- 开局
- 出牌
- 响应窗口
- 结算

#### rules 改动后

- 固定牌例测试
- wrapper 链路测试
- game 结算联调测试

#### ws 改动后

- 登录后建连
- 请求/响应
- 广播
- 重连恢复

---

## 完成定义补充

一个测试阶段只有满足以下条件才算完成：

1. 测试已写入仓库
2. 本地可执行
3. CI 可执行
4. 失败时有足够日志定位
5. 没有把关键测试永久跳过
6. 对新增错误码、协议字段、状态机分支有相应测试更新
```






