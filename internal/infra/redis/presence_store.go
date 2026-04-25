package redisinfra

import (
	"context"
	"fmt"
	"strconv"

	"github.com/redis/go-redis/v9"
)

// PresenceStore 是 room.PresenceStore 的 Redis 实现。
type PresenceStore struct {
	client *redis.Client
}

// NewPresenceStore 创建基于 Redis 的在线态存储实现。
func NewPresenceStore(client *redis.Client) *PresenceStore {
	return &PresenceStore{client: client}
}

// SetOnline 把指定用户标记为在线。
func (s *PresenceStore) SetOnline(ctx context.Context, userID int64) error {
	if err := s.client.Set(ctx, presenceKey(userID), "1", 0).Err(); err != nil {
		return fmt.Errorf("set presence online: %w", err)
	}
	return nil
}

// SetOffline 删除指定用户的在线标记。
func (s *PresenceStore) SetOffline(ctx context.Context, userID int64) error {
	if err := s.client.Del(ctx, presenceKey(userID)).Err(); err != nil {
		return fmt.Errorf("set presence offline: %w", err)
	}
	return nil
}

// IsOnline 查询单个用户当前是否在线。
func (s *PresenceStore) IsOnline(ctx context.Context, userID int64) (bool, error) {
	exists, err := s.client.Exists(ctx, presenceKey(userID)).Result()
	if err != nil {
		return false, fmt.Errorf("check presence: %w", err)
	}
	return exists == 1, nil
}

// GetOnlineMap 批量查询一组用户的在线状态。
func (s *PresenceStore) GetOnlineMap(ctx context.Context, userIDs []int64) (map[int64]bool, error) {
	result := make(map[int64]bool, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}
	pipe := s.client.Pipeline()
	cmds := make([]*redis.IntCmd, 0, len(userIDs))
	for _, userID := range userIDs {
		cmds = append(cmds, pipe.Exists(ctx, presenceKey(userID)))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("batch check presence: %w", err)
	}
	for i, userID := range userIDs {
		result[userID] = cmds[i].Val() == 1
	}
	return result, nil
}

// presenceKey 构造用户在线态在 Redis 中使用的 key。
func presenceKey(userID int64) string {
	return "presence:user:" + strconv.FormatInt(userID, 10)
}
