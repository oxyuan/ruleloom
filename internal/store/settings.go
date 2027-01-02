package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func (s *Store) GetConfig(ctx context.Context) (string, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, configKey).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrConfigMissing
	}
	if err != nil {
		return "", fmt.Errorf("读取规则配置失败: %w", err)
	}
	return value, nil
}

func (s *Store) SaveConfig(ctx context.Context, value string) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := s.db.ExecContext(
		ctx,
		`INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		configKey, value, now,
	); err != nil {
		return fmt.Errorf("保存规则配置失败: %w", err)
	}
	return nil
}
