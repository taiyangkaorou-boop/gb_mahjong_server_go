package testkit

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/infra/postgres"
)

// PostgresInstance 表示一个由测试临时启动的 PostgreSQL 容器实例。
type PostgresInstance struct {
	ContainerID string
	DSN         string
}

// StartPostgres 启动隔离的 PostgreSQL 容器，供集成测试使用。
func StartPostgres(t testing.TB) *PostgresInstance {
	t.Helper()
	ensureDockerAvailable(t)

	containerID := lastNonEmptyLine(runCommand(t, 2*time.Minute,
		"docker", "run", "-d", "-P",
		"-e", "POSTGRES_DB=mahjong_test",
		"-e", "POSTGRES_USER=mahjong",
		"-e", "POSTGRES_PASSWORD=mahjong",
		"postgres:16-alpine",
	))

	instance := &PostgresInstance{
		ContainerID: strings.TrimSpace(containerID),
	}
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", instance.ContainerID).Run()
	})

	portLine := strings.TrimSpace(runCommand(t, 10*time.Second, "docker", "port", instance.ContainerID, "5432/tcp"))
	instance.DSN = fmt.Sprintf("postgres://mahjong:mahjong@127.0.0.1:%s/mahjong_test?sslmode=disable", dockerHostPort(t, portLine))
	waitForPostgres(t, instance.DSN)
	return instance
}

// OpenDB 打开一个连接到测试容器的数据库连接池，并在测试结束后自动关闭。
func (p *PostgresInstance) OpenDB(t testing.TB) *sql.DB {
	t.Helper()
	db, err := postgres.Open(context.Background(), p.DSN)
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	return db
}

// ApplyAuthSchemaUp 执行 auth 所需的上行 migration。
func ApplyAuthSchemaUp(t testing.TB, db *sql.DB) {
	t.Helper()
	applySQLFile(t, db, filepath.Join(repoRoot(t), "migrations", "0001_users_sessions.up.sql"))
}

// ApplyAuthSchemaDown 执行 auth 所需的下行 migration。
func ApplyAuthSchemaDown(t testing.TB, db *sql.DB) {
	t.Helper()
	applySQLFile(t, db, filepath.Join(repoRoot(t), "migrations", "0001_users_sessions.down.sql"))
}

// ApplyRoomSchemaUp 执行 room/lobby 所需的上行 migration。
func ApplyRoomSchemaUp(t testing.TB, db *sql.DB) {
	t.Helper()
	applySQLFile(t, db, filepath.Join(repoRoot(t), "migrations", "0002_rooms_invites.up.sql"))
}

// ApplyRoomSchemaDown 执行 room/lobby 所需的下行 migration。
func ApplyRoomSchemaDown(t testing.TB, db *sql.DB) {
	t.Helper()
	applySQLFile(t, db, filepath.Join(repoRoot(t), "migrations", "0002_rooms_invites.down.sql"))
}

// ApplyMatchSchemaUp 执行 M4 对局持久化所需的上行 migration。
func ApplyMatchSchemaUp(t testing.TB, db *sql.DB) {
	t.Helper()
	applySQLFile(t, db, filepath.Join(repoRoot(t), "migrations", "0003_matches.up.sql"))
}

// ApplyMatchSchemaDown 执行 M4 对局持久化所需的下行 migration。
func ApplyMatchSchemaDown(t testing.TB, db *sql.DB) {
	t.Helper()
	applySQLFile(t, db, filepath.Join(repoRoot(t), "migrations", "0003_matches.down.sql"))
}

// TableExists 判断给定表是否已经在当前数据库中创建完成。
func TableExists(t testing.TB, db *sql.DB, tableName string) bool {
	t.Helper()
	const query = `
SELECT EXISTS (
	SELECT 1
	FROM information_schema.tables
	WHERE table_schema = 'public' AND table_name = $1
);`

	var exists bool
	if err := db.QueryRow(query, tableName).Scan(&exists); err != nil {
		t.Fatalf("查询表是否存在失败: %v", err)
	}
	return exists
}

// repoRoot 通过当前测试文件位置反推出仓库根目录。
func repoRoot(t testing.TB) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位测试工具文件路径")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(filename), "..", ".."))
}

// applySQLFile 读取并执行单个 SQL 文件。
func applySQLFile(t testing.TB, db *sql.DB, filePath string) {
	t.Helper()
	sqlBytes, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("读取 SQL 文件失败 %s: %v", filePath, err)
	}
	if _, err := db.Exec(string(sqlBytes)); err != nil {
		t.Fatalf("执行 SQL 文件失败 %s: %v", filePath, err)
	}
}

// ensureDockerAvailable 在当前机器不支持容器测试时优雅跳过。
func ensureDockerAvailable(t testing.TB) {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("未安装 docker，跳过容器集成测试")
	}
	if err := exec.Command("docker", "ps").Run(); err != nil {
		t.Skipf("docker daemon 不可用，跳过容器集成测试: %v", err)
	}
}

// runCommand 执行一条外部命令，并在失败时直接终止当前测试。
func runCommand(t testing.TB, timeout time.Duration, name string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("执行命令失败 %s %v: %v\n%s", name, args, err, string(output))
	}
	return string(output)
}

// dockerHostPort 从 `docker port` 输出里提取宿主机暴露端口。
func dockerHostPort(t testing.TB, line string) string {
	t.Helper()
	firstLine := strings.Split(strings.TrimSpace(line), "\n")[0]
	host, port, err := net.SplitHostPort(firstLine)
	if err != nil {
		t.Fatalf("解析 docker 端口输出失败 %q: %v", firstLine, err)
	}
	if host == "" {
		t.Fatalf("docker 端口输出缺少宿主机地址: %q", firstLine)
	}
	return port
}

// waitForPostgres 轮询直到数据库可以建立连接。
func waitForPostgres(t testing.TB, dsn string) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		db, err := postgres.Open(context.Background(), dsn)
		if err == nil {
			_ = db.Close()
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("PostgreSQL 在限定时间内未就绪: %s", dsn)
}

// lastNonEmptyLine 返回命令输出中的最后一行有效内容。
func lastNonEmptyLine(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" {
			return line
		}
	}
	return ""
}
