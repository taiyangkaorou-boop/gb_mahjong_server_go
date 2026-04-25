-- 需要先删除邀请与成员表，再删除房间表，避免外键依赖顺序冲突。
DROP TABLE IF EXISTS room_invites;
DROP TABLE IF EXISTS room_members;
DROP TABLE IF EXISTS rooms;
