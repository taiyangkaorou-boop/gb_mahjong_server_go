package redisinfra

import (
	"context"
	"fmt"
	"strconv"

	"github.com/redis/go-redis/v9"
)

// RoomRouteStore 是 room.RoomRouteStore 的 Redis 实现。
type RoomRouteStore struct {
	client *redis.Client
}

// NewRoomRouteStore 创建基于 Redis 的房间路由缓存实现。
func NewRoomRouteStore(client *redis.Client) *RoomRouteStore {
	return &RoomRouteStore{client: client}
}

// GetRoomID 读取用户当前所在房间的缓存路由。
func (s *RoomRouteStore) GetRoomID(ctx context.Context, userID int64) (int64, bool, error) {
	value, err := s.client.Get(ctx, roomRouteKey(userID)).Result()
	if err == redis.Nil {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("get room route: %w", err)
	}
	roomID, parseErr := strconv.ParseInt(value, 10, 64)
	if parseErr != nil {
		return 0, false, fmt.Errorf("parse room route: %w", parseErr)
	}
	return roomID, true, nil
}

// SetRoomID 写入用户当前所在房间的缓存路由。
func (s *RoomRouteStore) SetRoomID(ctx context.Context, userID int64, roomID int64) error {
	if err := s.client.Set(ctx, roomRouteKey(userID), strconv.FormatInt(roomID, 10), 0).Err(); err != nil {
		return fmt.Errorf("set room route: %w", err)
	}
	return nil
}

// ClearRoomID 清除用户当前所在房间的缓存路由。
func (s *RoomRouteStore) ClearRoomID(ctx context.Context, userID int64) error {
	if err := s.client.Del(ctx, roomRouteKey(userID)).Err(); err != nil {
		return fmt.Errorf("clear room route: %w", err)
	}
	return nil
}

// roomRouteKey 构造用户房间路由在 Redis 中使用的 key。
func roomRouteKey(userID int64) string {
	return "room_route:user:" + strconv.FormatInt(userID, 10)
}
