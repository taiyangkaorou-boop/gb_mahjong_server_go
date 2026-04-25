# 国标麻将后端 V1

一个使用 **Go + WebSocket + Protobuf + PostgreSQL + Redis** 实现的**国标麻将后端**项目。

本项目当前定位是：

> **后端优先、模块化单体、Room Actor、测试优先**

---

## 1. 项目目标

本项目的 V1 目标是实现一个可运行、可测试、可调试的国标麻将后端，支持：

- 用户注册
- 用户登录
- 用户鉴权
- 大厅
- 创建房间
- 邀请玩家进入房间
- 加入房间 / 离开房间
- 准备 / 开始游戏
- 国标麻将对局主流程
- 对局结算
- 战绩保存
- 断线重连

---

## 2. 技术选型

- 后端语言：**Go**
- 实时通信：**WebSocket**
- 协议编码：**Protobuf**
- 主数据库：**PostgreSQL**
- 缓存 / 在线态：**Redis**
- 规则计算：**GB-Mahjong（C++）**
- 规则接入方式：**薄 C ABI Wrapper + cgo**
- 架构风格：**模块化单体**
- 并发模型：**Room Actor**

---

## 3. 为什么不是微服务

V1 不采用微服务部署，而采用：

> **单体部署，微服务边界**

原因：

1. 当前需求仍在演进
2. 房间和对局是强状态、强顺序、强一致场景
3. C++ 规则库先以内嵌方式接入最稳妥
4. V1 更重视正确性、测试、调试和迭代效率

未来如有必要，可以按边界逐步拆分。

---

## 4. 为什么选 Go

相对 Rust，Go 更适合本项目 V1：

- 落地速度更快
- goroutine 很适合 Actor 模型
- 更容易组织服务端模块
- `go test` 和集成测试链路更顺畅
- 接 C++ 规则库的工程成本更低

---

## 5. 仓库结构

```text
/cmd/server

/docs
  ARCHITECTURE.md
  DATABASE_SCHEMA.md
  PROTO_DESIGN.md
  TEST_PLAN.md

/internal/app

/internal/modules/auth
/internal/modules/lobby
/internal/modules/room
/internal/modules/game
/internal/modules/history
/internal/modules/rules

/internal/adapters/ws
/internal/adapters/rules/gbmj

/internal/infra/postgres
/internal/infra/redis

/internal/platform/config
/internal/platform/log
/internal/platform/clock
/internal/platform/idgen

/proto

/third_party/GB-Mahjong

/tests/integration
/tests/e2e

/AGENTS.md
/TODO.md
/README.md
```

---

## 6. 运行时规则引擎

服务进程默认使用真实 `GB-Mahjong` bridge。

- 默认：`RULE_ENGINE=gbmj`
- 回退：`RULE_ENGINE=mock`

其中：

- `gbmj` 用于本地联调和真实运行时验证
- `mock` 主要用于需要稳定牌流的开发调试或测试替身场景
