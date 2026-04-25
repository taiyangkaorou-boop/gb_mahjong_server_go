#!/usr/bin/env bash

set -euo pipefail

# loadtest_local.sh 用于在本机快速拉起依赖、启动服务并执行一轮压测。
#
# 默认会：
# 1. 启动 docker-compose 中的 PostgreSQL / Redis
# 2. 重置数据库并执行 migrations
# 3. 以 RULE_ENGINE=mock 启动服务
# 4. 运行 cmd/loadtest 压测程序
#
# 典型用法：
#   CLIENTS=200 MODE=match ROOM_SIZE=4 ./scripts/loadtest_local.sh
#   CLIENTS=2000 MODE=auth WORKERS=64 ./scripts/loadtest_local.sh

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT_DIR}"

HTTP_HOST="${HTTP_HOST:-127.0.0.1}"
HTTP_PORT="${HTTP_PORT:-18080}"
HTTP_ADDR="${HTTP_ADDR:-:${HTTP_PORT}}"
WS_URL="${WS_URL:-ws://${HTTP_HOST}:${HTTP_PORT}/ws}"

POSTGRES_DSN="${POSTGRES_DSN:-postgres://mahjong:mahjong@127.0.0.1:5432/mahjong?sslmode=disable}"
REDIS_ADDR="${REDIS_ADDR:-127.0.0.1:6379}"
RULE_ENGINE="${RULE_ENGINE:-mock}"

MODE="${MODE:-match}"
CLIENTS="${CLIENTS:-200}"
ROOM_SIZE="${ROOM_SIZE:-4}"
WORKERS="${WORKERS:-16}"
HOLD="${HOLD:-20s}"
REQUEST_TIMEOUT="${REQUEST_TIMEOUT:-8s}"
USERNAME_PREFIX="${USERNAME_PREFIX:-loadtest-$(date +%s)}"
PASSWORD="${PASSWORD:-secret123}"
GOCACHE_DIR="${GOCACHE_DIR:-/tmp/go-build}"

RESET_DB="${RESET_DB:-1}"
FLUSH_REDIS="${FLUSH_REDIS:-1}"
START_SERVER="${START_SERVER:-1}"
KEEP_SERVER="${KEEP_SERVER:-0}"
SERVER_LOG="${SERVER_LOG:-/tmp/gb_mahjong_server_loadtest.log}"

SERVER_PID=""

# cleanup 在脚本退出时按需回收本轮启动的服务进程。
cleanup() {
  if [[ -n "${SERVER_PID}" && "${KEEP_SERVER}" != "1" ]]; then
    kill "${SERVER_PID}" >/dev/null 2>&1 || true
    wait "${SERVER_PID}" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

# require_cmd 确保当前机器具备执行脚本所需的命令。
require_cmd() {
  local name="$1"
  if ! command -v "${name}" >/dev/null 2>&1; then
    echo "缺少命令: ${name}" >&2
    exit 1
  fi
}

# wait_http_ready 轮询直到本地服务健康检查返回成功。
wait_http_ready() {
  local url="$1"
  for _ in $(seq 1 120); do
    if curl -fsS "${url}" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "服务在限定时间内未就绪: ${url}" >&2
  exit 1
}

# wait_postgres_ready 轮询直到 compose 中的 PostgreSQL 可以接收连接。
wait_postgres_ready() {
  for _ in $(seq 1 120); do
    if docker compose exec -T postgres pg_isready -U mahjong -d mahjong >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "PostgreSQL 在限定时间内未就绪" >&2
  exit 1
}

# wait_redis_ready 轮询直到 compose 中的 Redis 可以响应 PING。
wait_redis_ready() {
  for _ in $(seq 1 120); do
    if docker compose exec -T redis redis-cli ping >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "Redis 在限定时间内未就绪" >&2
  exit 1
}

# reset_database 把本地 PostgreSQL 重置到干净状态。
reset_database() {
  docker compose exec -T postgres psql -U mahjong -d mahjong -v ON_ERROR_STOP=1 \
    -c "DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public;"
}

# apply_migrations 依次执行仓库中的全部 up migration。
apply_migrations() {
  for sql_file in migrations/*.up.sql; do
    echo "apply migration: ${sql_file}"
    docker compose exec -T postgres psql -U mahjong -d mahjong -v ON_ERROR_STOP=1 < "${sql_file}"
  done
}

# flush_redis 清理 Redis 中的在线态与房间路由缓存。
flush_redis() {
  docker compose exec -T redis redis-cli FLUSHALL >/dev/null
}

require_cmd docker
require_cmd curl
require_cmd go
mkdir -p "${GOCACHE_DIR}"

echo "==> 当前 ulimit -n: $(ulimit -n)"
echo "==> 启动 PostgreSQL / Redis"
docker compose up -d postgres redis
wait_postgres_ready
wait_redis_ready

if [[ "${RESET_DB}" == "1" ]]; then
  echo "==> 重置数据库"
  reset_database
fi

echo "==> 执行 migrations"
apply_migrations

if [[ "${FLUSH_REDIS}" == "1" ]]; then
  echo "==> 清空 Redis"
  flush_redis
fi

if [[ "${START_SERVER}" == "1" ]]; then
  echo "==> 启动 Go 服务端"
  echo "    RULE_ENGINE=${RULE_ENGINE}"
  echo "    HTTP_ADDR=${HTTP_ADDR}"
  echo "    POSTGRES_DSN=${POSTGRES_DSN}"
  echo "    REDIS_ADDR=${REDIS_ADDR}"
  echo "    GOCACHE=${GOCACHE_DIR}"
  GOCACHE="${GOCACHE_DIR}" \
  RULE_ENGINE="${RULE_ENGINE}" \
  HTTP_ADDR="${HTTP_ADDR}" \
  POSTGRES_DSN="${POSTGRES_DSN}" \
  REDIS_ADDR="${REDIS_ADDR}" \
  go run ./cmd/server > "${SERVER_LOG}" 2>&1 &
  SERVER_PID="$!"
  wait_http_ready "http://${HTTP_HOST}:${HTTP_PORT}/healthz"
  echo "==> 服务已就绪，日志输出: ${SERVER_LOG}"
fi

echo "==> 开始压测"
echo "    mode=${MODE}"
echo "    clients=${CLIENTS}"
echo "    room_size=${ROOM_SIZE}"
echo "    workers=${WORKERS}"
echo "    hold=${HOLD}"
echo "    ws_url=${WS_URL}"

GOCACHE="${GOCACHE_DIR}" \
go run ./cmd/loadtest \
  -ws-url "${WS_URL}" \
  -mode "${MODE}" \
  -clients "${CLIENTS}" \
  -room-size "${ROOM_SIZE}" \
  -workers "${WORKERS}" \
  -hold "${HOLD}" \
  -request-timeout "${REQUEST_TIMEOUT}" \
  -username-prefix "${USERNAME_PREFIX}" \
  -password "${PASSWORD}"
