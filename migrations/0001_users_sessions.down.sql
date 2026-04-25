-- 需要先删 user_sessions，再删 users，避免外键依赖顺序冲突。
DROP TABLE IF EXISTS user_sessions;
DROP TABLE IF EXISTS users;
