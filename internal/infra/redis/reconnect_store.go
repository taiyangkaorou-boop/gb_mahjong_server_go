package redisinfra

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// ReconnectStore 是 room.ReconnectStore 的 Redis 实现。
type ReconnectStore struct {
	client *redis.Client
}

// NewReconnectStore 创建基于 Redis 的重连辅助信息存储实现。
func NewReconnectStore(client *redis.Client) *ReconnectStore {
	return &ReconnectStore{client: client}
}

// SaveRoomID 保存指定用户最近一次断线时所在房间，并附带 TTL。
func (s *ReconnectStore) SaveRoomID(ctx context.Context, userID int64, roomID int64, ttl time.Duration) error {
	if err := s.client.Set(ctx, reconnectKey(userID), strconv.FormatInt(roomID, 10), ttl).Err(); err != nil {
		return fmt.Errorf("save reconnect room id: %w", err)
	}
	return nil
}

// GetRoomID 读取指定用户最近一次断线时所在房间。
func (s *ReconnectStore) GetRoomID(ctx context.Context, userID int64) (int64, bool, error) {
	value, err := s.client.Get(ctx, reconnectKey(userID)).Result()
	if err == redis.Nil {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("get reconnect room id: %w", err)
	}
	roomID, parseErr := strconv.ParseInt(value, 10, 64)
	if parseErr != nil {
		return 0, false, fmt.Errorf("parse reconnect room id: %w", parseErr)
	}
	return roomID, true, nil
}

// ClearRoomID 清理指定用户的重连辅助信息。
func (s *ReconnectStore) ClearRoomID(ctx context.Context, userID int64) error {
	if err := s.client.Del(ctx, reconnectKey(userID)).Err(); err != nil {
		return fmt.Errorf("clear reconnect room id: %w", err)
	}
	return nil
}

// reconnectKey 构造用户重连辅助信息在 Redis 中使用的 key。
func reconnectKey(userID int64) string {
	return "reconnect:user:" + strconv.FormatInt(userID, 10)
}
