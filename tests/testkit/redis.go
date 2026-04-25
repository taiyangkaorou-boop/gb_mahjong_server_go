package testkit

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	redisinfra "github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/infra/redis"
)

// RedisInstance 表示一个由测试临时启动的 Redis 容器实例。
type RedisInstance struct {
	ContainerID string
	Addr        string
}

// StartRedis 启动隔离的 Redis 容器，供后续集成测试复用。
func StartRedis(t testing.TB) *RedisInstance {
	t.Helper()
	ensureDockerAvailable(t)

	containerID := lastNonEmptyLine(runCommand(t, 2*time.Minute, "docker", "run", "-d", "-P", "redis:7-alpine"))
	instance := &RedisInstance{ContainerID: strings.TrimSpace(containerID)}
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", instance.ContainerID).Run()
	})

	portLine := strings.TrimSpace(runCommand(t, 10*time.Second, "docker", "port", instance.ContainerID, "6379/tcp"))
	instance.Addr = fmt.Sprintf("127.0.0.1:%s", dockerHostPort(t, portLine))
	waitForRedis(t, instance.Addr)
	return instance
}

// waitForRedis 轮询直到 Redis 可以完成 Ping。
func waitForRedis(t testing.TB, addr string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		client, err := redisinfra.New(context.Background(), addr, "", 0)
		if err == nil {
			_ = client.Close()
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("Redis 在限定时间内未就绪: %s", addr)
}
