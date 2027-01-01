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

var (
	ErrNotFound      = errors.New("规则不存在")
	ErrConflict      = errors.New("规则已被其他人修改")
	ErrConfigMissing = errors.New("规则配置不存在")
)

const configKey = "ruleset"

type Rule struct {
	ID        int64
	Name      string
	Document  rule.Document
	Revision  int
	CreatedAt string
	UpdatedAt string
}

type MatchLog struct {
	ID              int64
	RuleID          int64
	Scope           string
	RuleName        string
	RuleRevision    int
	RuleDescription string
	Data            json.RawMessage
	Matched         bool
	Trace           string
	TraceEntries    []rule.TraceEntry
	Err             string
	CreatedAt       string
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
	for _, pragma := range []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA busy_timeout=5000`,
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("初始化数据库参数失败: %w", err)
		}
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS rules (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		document TEXT NOT NULL,
		revision INTEGER NOT NULL DEFAULT 1,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化数据表失败: %w", err)
	}
	if err := ensureRevisionColumn(db); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS match_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		rule_id INTEGER NOT NULL,
		scope TEXT NOT NULL DEFAULT '',
		rule_name TEXT NOT NULL,
		rule_revision INTEGER NOT NULL,
		rule_description TEXT NOT NULL,
		data TEXT NOT NULL,
		matched INTEGER NOT NULL,
		trace TEXT NOT NULL,
		trace_entries TEXT NOT NULL,
		error TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL
	)`); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化匹配日志表失败: %w", err)
	}
	if err := ensureColumn(db, "match_logs", "scope", `ALTER TABLE match_logs ADD COLUMN scope TEXT NOT NULL DEFAULT ''`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化配置表失败: %w", err)
	}
	return &Store{db: db}, nil
}

func ensureRevisionColumn(db *sql.DB) error {
	return ensureColumn(db, "rules", "revision", `ALTER TABLE rules ADD COLUMN revision INTEGER NOT NULL DEFAULT 1`)
}

func ensureColumn(db *sql.DB, table, column, migration string) error {
	exists, err := columnExists(db, table, column)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	if _, err := db.Exec(migration); err != nil {
		return fmt.Errorf("升级 %s 表结构失败: %w", table, err)
	}
	return nil
}

func columnExists(db *sql.DB, table, column string) (bool, error) {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, fmt.Errorf("读取 %s 表结构失败: %w", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid        int
			name       string
			dataType   string
			notNull    int
			defaultV   any
			primaryKey int
		)
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultV, &primaryKey); err != nil {
			return false, fmt.Errorf("解析 %s 表结构失败: %w", table, err)
		}
		if name == column {
			return true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("遍历 %s 表结构失败: %w", table, err)
	}
	return false, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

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

func (s *Store) Create(ctx context.Context, name string, doc rule.Document) (Rule, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return Rule{}, fmt.Errorf("序列化规则文档失败: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.ExecContext(
		ctx,
		`INSERT INTO rules (name, document, revision, created_at, updated_at) VALUES (?, ?, 1, ?, ?)`,
		name, string(raw), now, now,
	)
	if err != nil {
		return Rule{}, fmt.Errorf("保存规则失败: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Rule{}, fmt.Errorf("读取规则编号失败: %w", err)
	}
	return Rule{ID: id, Name: name, Document: doc, Revision: 1, CreatedAt: now, UpdatedAt: now}, nil
}

func (s *Store) Update(ctx context.Context, id int64, name string, doc rule.Document, expectedRevision *int) (Rule, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return Rule{}, fmt.Errorf("序列化规则文档失败: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	query := `UPDATE rules SET name = ?, document = ?, updated_at = ?, revision = revision + 1 WHERE id = ?`
	args := []any{name, string(raw), now, id}
	if expectedRevision != nil {
		query = `UPDATE rules SET name = ?, document = ?, updated_at = ?, revision = revision + 1 WHERE id = ? AND revision = ?`
		args = append(args, *expectedRevision)
	}
	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return Rule{}, fmt.Errorf("更新规则失败: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Rule{}, fmt.Errorf("读取更新结果失败: %w", err)
	}
	if affected == 0 {
		if expectedRevision != nil {
			if _, err := s.Get(ctx, id); err != nil {
				return Rule{}, err
			}
			return Rule{}, ErrConflict
		}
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
		`SELECT id, name, document, revision, created_at, updated_at FROM rules WHERE id = ?`,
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
		`SELECT id, name, document, revision, created_at, updated_at FROM rules ORDER BY id DESC`,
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

func (s *Store) CreateMatch(ctx context.Context, entry MatchLog) (MatchLog, error) {
	data := entry.Data
	if len(data) == 0 {
		data = json.RawMessage("{}")
	}
	entries := entry.TraceEntries
	if entries == nil {
		entries = []rule.TraceEntry{}
	}
	rawEntries, err := json.Marshal(entries)
	if err != nil {
		return MatchLog{}, fmt.Errorf("序列化匹配过程失败: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.ExecContext(
		ctx,
		`INSERT INTO match_logs (
			rule_id, scope, rule_name, rule_revision, rule_description, data, matched, trace, trace_entries, error, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.RuleID, entry.Scope, entry.RuleName, entry.RuleRevision, entry.RuleDescription,
		string(data), boolToInt(entry.Matched), entry.Trace, string(rawEntries), entry.Err, now,
	)
	if err != nil {
		return MatchLog{}, fmt.Errorf("保存匹配日志失败: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return MatchLog{}, fmt.Errorf("读取匹配日志编号失败: %w", err)
	}
	entry.ID = id
	entry.Data = data
	entry.TraceEntries = entries
	entry.CreatedAt = now
	return entry, nil
}

func (s *Store) GetMatch(ctx context.Context, id int64) (MatchLog, error) {
	row := s.db.QueryRowContext(
		ctx,
		`SELECT id, rule_id, scope, rule_name, rule_revision, rule_description, data, matched, trace, trace_entries, error, created_at
		FROM match_logs WHERE id = ?`,
		id,
	)
	record, err := scanMatch(row)
	if errors.Is(err, sql.ErrNoRows) {
		return MatchLog{}, ErrNotFound
	}
	return record, err
}

func (s *Store) ListMatches(ctx context.Context) ([]MatchLog, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, rule_id, scope, rule_name, rule_revision, rule_description, data, matched, trace, trace_entries, error, created_at
		FROM match_logs ORDER BY id DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("读取匹配日志列表失败: %w", err)
	}
	defer rows.Close()
	records := make([]MatchLog, 0)
	for rows.Next() {
		record, err := scanMatch(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历匹配日志列表失败: %w", err)
	}
	return records, nil
}

func scanMatch(scanner rowScanner) (MatchLog, error) {
	var (
		record     MatchLog
		data       string
		matched    int
		rawEntries string
	)
	if err := scanner.Scan(
		&record.ID, &record.RuleID, &record.Scope, &record.RuleName, &record.RuleRevision, &record.RuleDescription,
		&data, &matched, &record.Trace, &rawEntries, &record.Err, &record.CreatedAt,
	); err != nil {
		return MatchLog{}, err
	}
	record.Data = json.RawMessage(data)
	record.Matched = matched != 0
	if err := json.Unmarshal([]byte(rawEntries), &record.TraceEntries); err != nil {
		return MatchLog{}, fmt.Errorf("解析匹配过程失败: %w", err)
	}
	if record.TraceEntries == nil {
		record.TraceEntries = []rule.TraceEntry{}
	}
	return record, nil
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRule(scanner rowScanner) (Rule, error) {
	var (
		record Rule
		raw    string
	)
	if err := scanner.Scan(&record.ID, &record.Name, &raw, &record.Revision, &record.CreatedAt, &record.UpdatedAt); err != nil {
		return Rule{}, err
	}
	if err := json.Unmarshal([]byte(raw), &record.Document); err != nil {
		return Rule{}, fmt.Errorf("解析规则文档失败: %w", err)
	}
	return record, nil
}
