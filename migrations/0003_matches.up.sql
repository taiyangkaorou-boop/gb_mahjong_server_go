-- matches 保存每局对局的最小生命周期元数据。
CREATE TABLE IF NOT EXISTS matches (
    id BIGSERIAL PRIMARY KEY,
    room_id BIGINT NOT NULL REFERENCES rooms(id),
    round_no INT NOT NULL,
    state VARCHAR(32) NOT NULL,
    dealer_seat INT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    ended_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- match_players 保存一次对局的参赛玩家与最终分数字段。
CREATE TABLE IF NOT EXISTS match_players (
    id BIGSERIAL PRIMARY KEY,
    match_id BIGINT NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id),
    seat_no INT NOT NULL,
    initial_score INT NOT NULL DEFAULT 0,
    final_score INT NULL,
    CONSTRAINT uq_match_players_match_user UNIQUE (match_id, user_id),
    CONSTRAINT uq_match_players_match_seat UNIQUE (match_id, seat_no)
);

-- match_events 记录 Actor 处理后生成的顺序事件日志。
CREATE TABLE IF NOT EXISTS match_events (
    id BIGSERIAL PRIMARY KEY,
    match_id BIGINT NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    seq BIGINT NOT NULL,
    event_type VARCHAR(64) NOT NULL,
    actor_user_id BIGINT NULL REFERENCES users(id),
    payload_json JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT uq_match_events_match_seq UNIQUE (match_id, seq)
);

-- 支持按房间和开局时间回查最近对局。
CREATE INDEX IF NOT EXISTS idx_matches_room_started_at ON matches(room_id, started_at DESC);
-- 支持按用户回查参与过的对局。
CREATE INDEX IF NOT EXISTS idx_match_players_user_id ON match_players(user_id);
-- 支持按对局顺序读取事件流。
CREATE INDEX IF NOT EXISTS idx_match_events_match_seq ON match_events(match_id, seq);
