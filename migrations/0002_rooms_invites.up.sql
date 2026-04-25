-- rooms 保存房间基础配置与生命周期状态。
CREATE TABLE IF NOT EXISTS rooms (
    id BIGSERIAL PRIMARY KEY,
    room_code VARCHAR(16) NOT NULL,
    owner_user_id BIGINT NOT NULL REFERENCES users(id),
    state VARCHAR(32) NOT NULL,
    is_public BOOLEAN NOT NULL DEFAULT FALSE,
    max_players INT NOT NULL DEFAULT 4,
    rule_set VARCHAR(64) NOT NULL,
    rounds_limit INT NOT NULL DEFAULT 1,
    allow_mid_join BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    closed_at TIMESTAMPTZ NULL,
    CONSTRAINT uq_rooms_room_code UNIQUE (room_code)
);

-- room_members 保存房间成员、座位号与当前成员状态。
CREATE TABLE IF NOT EXISTS room_members (
    id BIGSERIAL PRIMARY KEY,
    room_id BIGINT NOT NULL REFERENCES rooms(id),
    user_id BIGINT NOT NULL REFERENCES users(id),
    seat_no INT NOT NULL,
    member_state VARCHAR(32) NOT NULL,
    is_owner BOOLEAN NOT NULL DEFAULT FALSE,
    joined_at TIMESTAMPTZ NOT NULL,
    left_at TIMESTAMPTZ NULL,
    CONSTRAINT uq_room_members_room_user UNIQUE (room_id, user_id),
    CONSTRAINT uq_room_members_room_seat UNIQUE (room_id, seat_no)
);

-- room_invites 保存房间邀请记录及其处理状态。
CREATE TABLE IF NOT EXISTS room_invites (
    id BIGSERIAL PRIMARY KEY,
    room_id BIGINT NOT NULL REFERENCES rooms(id),
    inviter_user_id BIGINT NOT NULL REFERENCES users(id),
    invitee_user_id BIGINT NOT NULL REFERENCES users(id),
    status VARCHAR(32) NOT NULL,
    expired_at TIMESTAMPTZ NOT NULL,
    handled_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL
);

-- 加速按房主或创建时间回溯房间基础信息。
CREATE INDEX IF NOT EXISTS idx_rooms_owner_user_id ON rooms(owner_user_id);
-- 加速大厅按状态和公开属性筛选房间列表。
CREATE INDEX IF NOT EXISTS idx_rooms_state_public_created_at ON rooms(state, is_public, created_at DESC);
-- 加速按用户和状态查询其当前活跃房间成员关系。
CREATE INDEX IF NOT EXISTS idx_room_members_user_state ON room_members(user_id, member_state);
-- 加速按房间读取成员列表和活跃成员过滤。
CREATE INDEX IF NOT EXISTS idx_room_members_room_state ON room_members(room_id, member_state);
-- 加速查询用户收到的待处理邀请列表。
CREATE INDEX IF NOT EXISTS idx_room_invites_invitee_status_created_at ON room_invites(invitee_user_id, status, created_at DESC);
-- 加速查询单房间下的邀请状态和去重逻辑。
CREATE INDEX IF NOT EXISTS idx_room_invites_room_status ON room_invites(room_id, status);
-- 支持按过期时间批量扫描待失效邀请。
CREATE INDEX IF NOT EXISTS idx_room_invites_expired_at ON room_invites(expired_at);
