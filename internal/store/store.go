package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/oxyuan/ruleforge/rule"
	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("规则不存在")

type Rule struct {
	ID        int64
	Name      string
	Document  rule.Document
	CreatedAt string
	UpdatedAt string
}

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if !strings.HasPrefix(path, "file:") && path != ":memory:" {
		dir := filepath.Dir(path)
		if dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("创建数据目录失败: %w", err)
			}
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS rules (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		document TEXT NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化数据表失败: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) Create(ctx context.Context, name string, doc rule.Document) (Rule, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return Rule{}, fmt.Errorf("序列化规则文档失败: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.ExecContext(
		ctx,
		`INSERT INTO rules (name, document, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		name, string(raw), now, now,
	)
	if err != nil {
		return Rule{}, fmt.Errorf("保存规则失败: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Rule{}, fmt.Errorf("读取规则编号失败: %w", err)
	}
	return Rule{ID: id, Name: name, Document: doc, CreatedAt: now, UpdatedAt: now}, nil
}

func (s *Store) Update(ctx context.Context, id int64, name string, doc rule.Document) (Rule, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return Rule{}, fmt.Errorf("序列化规则文档失败: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.ExecContext(
		ctx,
		`UPDATE rules SET name = ?, document = ?, updated_at = ? WHERE id = ?`,
		name, string(raw), now, id,
	)
	if err != nil {
		return Rule{}, fmt.Errorf("更新规则失败: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Rule{}, fmt.Errorf("读取更新结果失败: %w", err)
	}
	if affected == 0 {
		return Rule{}, ErrNotFound
	}
	return s.Get(ctx, id)
}

func (s *Store) Delete(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM rules WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("删除规则失败: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("读取删除结果失败: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) Get(ctx context.Context, id int64) (Rule, error) {
	row := s.db.QueryRowContext(
		ctx,
		`SELECT id, name, document, created_at, updated_at FROM rules WHERE id = ?`,
		id,
	)
	record, err := scanRule(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Rule{}, ErrNotFound
	}
	return record, err
}

func (s *Store) List(ctx context.Context) ([]Rule, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, name, document, created_at, updated_at FROM rules ORDER BY id DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("读取规则列表失败: %w", err)
	}
	defer rows.Close()
	records := make([]Rule, 0)
	for rows.Next() {
		record, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历规则列表失败: %w", err)
	}
	return records, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRule(scanner rowScanner) (Rule, error) {
	var (
		record Rule
		raw    string
	)
	if err := scanner.Scan(&record.ID, &record.Name, &raw, &record.CreatedAt, &record.UpdatedAt); err != nil {
		return Rule{}, err
	}
	if err := json.Unmarshal([]byte(raw), &record.Document); err != nil {
		return Rule{}, fmt.Errorf("解析规则文档失败: %w", err)
	}
	return record, nil
}
