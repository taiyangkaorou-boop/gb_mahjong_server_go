# APP_NAME 定义默认构建产物名称。
APP_NAME := gb-mahjong-server

.PHONY: proto test build run fmt

# proto 负责重新生成 protobuf 对应的 Go 代码。
proto:
	./scripts/gen_proto.sh

# test 运行当前仓库的全部单元测试与集成测试。
test:
	go test ./...

# build 构建服务端可执行文件到 bin 目录。
build:
	go build -o bin/$(APP_NAME) ./cmd/server

# run 直接以开发模式启动服务进程。
run:
	go run ./cmd/server

# fmt 对主要 Go 源码目录执行 gofmt。
fmt:
	gofmt -w cmd internal tests
