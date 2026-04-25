-- users 保存应用层账号信息，绝不落明文密码；
-- auth 模块只会持久化密码哈希值。
CREATE TABLE IF NOT EXISTS users (
    id BIGSERIAL PRIMARY KEY,
    username VARCHAR(64) NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    status VARCHAR(32) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

-- user_sessions 保存不透明 session token 的哈希值。
-- 原始 token 只返回给客户端，服务端只用 token_hash 做查找和撤销。
CREATE TABLE IF NOT EXISTS user_sessions (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    token_hash VARCHAR(128) NOT NULL UNIQUE,
    status VARCHAR(32) NOT NULL,
    client_ip INET NULL,
    user_agent TEXT NULL,
    expired_at TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ NULL
);

-- 加速按用户与状态查询 session 生命周期和审计记录。
CREATE INDEX IF NOT EXISTS idx_user_sessions_user_id_status ON user_sessions(user_id, status);
-- 支持按过期时间扫描活跃 session，方便清理任务批量回收。
CREATE INDEX IF NOT EXISTS idx_user_sessions_expired_at ON user_sessions(expired_at);
