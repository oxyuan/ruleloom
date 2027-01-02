package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/oxyuan/ruleforge/rule"
	_ "modernc.org/sqlite"
)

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
		version INTEGER NOT NULL DEFAULT 1,
		archived_at TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化数据表失败: %w", err)
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS match_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		rule_id INTEGER NOT NULL,
		scope TEXT NOT NULL DEFAULT '',
		rule_name TEXT NOT NULL,
		rule_version INTEGER NOT NULL,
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
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS rule_versions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		rule_id INTEGER NOT NULL,
		version INTEGER NOT NULL,
		name TEXT NOT NULL,
		scope TEXT NOT NULL,
		document TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		UNIQUE(rule_id, version)
	)`); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化规则版本表失败: %w", err)
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化配置表失败: %w", err)
	}
	for _, migrate := range []func(*sql.DB) error{migrateRules, migrateMatchLogs, backfillRuleVersions} {
		if err := migrate(db); err != nil {
			db.Close()
			return nil, err
		}
	}
	return &Store{db: db}, nil
}

func migrateRules(db *sql.DB) error {
	hasVersion, err := columnExists(db, "rules", "version")
	if err != nil {
		return err
	}
	hasRevision, err := columnExists(db, "rules", "revision")
	if err != nil {
		return err
	}
	switch {
	case !hasVersion && hasRevision:
		if _, err := db.Exec(`ALTER TABLE rules RENAME COLUMN revision TO version`); err != nil {
			return fmt.Errorf("升级 rules 表结构失败: %w", err)
		}
	case !hasVersion:
		if _, err := db.Exec(`ALTER TABLE rules ADD COLUMN version INTEGER NOT NULL DEFAULT 1`); err != nil {
			return fmt.Errorf("升级 rules 表结构失败: %w", err)
		}
	}
	if err := ensureColumn(db, "rules", "archived_at", `ALTER TABLE rules ADD COLUMN archived_at TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	return nil
}

func migrateMatchLogs(db *sql.DB) error {
	if err := ensureColumn(db, "match_logs", "scope", `ALTER TABLE match_logs ADD COLUMN scope TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	hasVersion, err := columnExists(db, "match_logs", "rule_version")
	if err != nil {
		return err
	}
	hasRevision, err := columnExists(db, "match_logs", "rule_revision")
	if err != nil {
		return err
	}
	switch {
	case !hasVersion && hasRevision:
		if _, err := db.Exec(`ALTER TABLE match_logs RENAME COLUMN rule_revision TO rule_version`); err != nil {
			return fmt.Errorf("升级 match_logs 表结构失败: %w", err)
		}
	case !hasVersion:
		if _, err := db.Exec(`ALTER TABLE match_logs ADD COLUMN rule_version INTEGER NOT NULL DEFAULT 1`); err != nil {
			return fmt.Errorf("升级 match_logs 表结构失败: %w", err)
		}
	}
	return nil
}

func backfillRuleVersions(db *sql.DB) error {
	rows, err := db.Query(`
		SELECT r.id, r.version, r.name, r.document, r.created_at
		FROM rules r
		LEFT JOIN rule_versions v ON v.rule_id = r.id AND v.version = r.version
		WHERE v.id IS NULL
	`)
	if err != nil {
		return fmt.Errorf("读取待补齐的规则版本失败: %w", err)
	}
	type pendingVersion struct {
		ruleID    int64
		version   int
		name      string
		raw       string
		createdAt string
	}
	pending := make([]pendingVersion, 0)
	for rows.Next() {
		var item pendingVersion
		if err := rows.Scan(&item.ruleID, &item.version, &item.name, &item.raw, &item.createdAt); err != nil {
			rows.Close()
			return fmt.Errorf("解析待补齐的规则版本失败: %w", err)
		}
		pending = append(pending, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("遍历待补齐的规则版本失败: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("关闭规则版本遍历失败: %w", err)
	}
	for _, item := range pending {
		var doc rule.Document
		if err := json.Unmarshal([]byte(item.raw), &doc); err != nil {
			return fmt.Errorf("解析规则 %d 的文档失败: %w", item.ruleID, err)
		}
		if _, err := db.Exec(
			`INSERT OR IGNORE INTO rule_versions (rule_id, version, name, scope, document, description, created_at)
			VALUES (?, ?, ?, ?, ?, '', ?)`,
			item.ruleID, item.version, item.name, doc.Scope, item.raw, item.createdAt,
		); err != nil {
			return fmt.Errorf("补齐规则 %d 的版本失败: %w", item.ruleID, err)
		}
	}
	return nil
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
