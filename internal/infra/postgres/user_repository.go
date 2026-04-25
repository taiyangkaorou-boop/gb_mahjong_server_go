package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/taiyangkaorou-boop/gb_mahjong_server_go/internal/modules/auth"
)

// UserRepository 是 auth.UserRepository 的 PostgreSQL 实现。
type UserRepository struct {
	db *sql.DB
}

// NewUserRepository 用共享连接池创建用户仓储。
func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

// Create 持久化一个新用户并回填数据库生成字段。
func (r *UserRepository) Create(ctx context.Context, user auth.User) (auth.User, error) {
	query := `
INSERT INTO users (username, password_hash, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, username, password_hash, status, created_at, updated_at;
`
	var created auth.User
	if err := r.db.QueryRowContext(ctx, query,
		user.Username,
		user.PasswordHash,
		string(user.Status),
		user.CreatedAt,
		user.UpdatedAt,
	).Scan(
		&created.ID,
		&created.Username,
		&created.PasswordHash,
		&created.Status,
		&created.CreatedAt,
		&created.UpdatedAt,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return auth.User{}, auth.ErrUsernameTaken
		}
		return auth.User{}, fmt.Errorf("insert user: %w", err)
	}
	return created, nil
}

// GetByUsername 按用户名读取单个用户记录。
func (r *UserRepository) GetByUsername(ctx context.Context, username string) (auth.User, error) {
	query := `
SELECT id, username, password_hash, status, created_at, updated_at
FROM users
WHERE username = $1;
`
	var user auth.User
	if err := r.db.QueryRowContext(ctx, query, username).Scan(
		&user.ID,
		&user.Username,
		&user.PasswordHash,
		&user.Status,
		&user.CreatedAt,
		&user.UpdatedAt,
	); err != nil {
		return auth.User{}, err
	}
	return user, nil
}

// GetByID 按主键读取用户，供 session 鉴权后的身份恢复使用。
func (r *UserRepository) GetByID(ctx context.Context, id int64) (auth.User, error) {
	query := `
SELECT id, username, password_hash, status, created_at, updated_at
FROM users
WHERE id = $1;
`
	var user auth.User
	if err := r.db.QueryRowContext(ctx, query, id).Scan(
		&user.ID,
		&user.Username,
		&user.PasswordHash,
		&user.Status,
		&user.CreatedAt,
		&user.UpdatedAt,
	); err != nil {
		return auth.User{}, err
	}
	return user, nil
}
