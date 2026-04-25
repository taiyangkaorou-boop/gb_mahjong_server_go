-- 需要先删除从表，再删除 matches 主表，避免外键依赖冲突。
DROP TABLE IF EXISTS match_events;
DROP TABLE IF EXISTS match_players;
DROP TABLE IF EXISTS matches;
