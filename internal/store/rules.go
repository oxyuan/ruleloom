package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/oxyuan/ruleforge/rule"
)

func (s *Store) Create(ctx context.Context, name string, doc rule.Document, description string) (Rule, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return Rule{}, fmt.Errorf("序列化规则文档失败: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Rule{}, fmt.Errorf("开启规则事务失败: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(
		ctx,
		`INSERT INTO rules (name, document, version, archived_at, created_at, updated_at) VALUES (?, ?, 1, '', ?, ?)`,
		name, string(raw), now, now,
	)
	if err != nil {
		return Rule{}, fmt.Errorf("保存规则失败: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Rule{}, fmt.Errorf("读取规则编号失败: %w", err)
	}
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO rule_versions (rule_id, version, name, scope, document, description, created_at)
		VALUES (?, 1, ?, ?, ?, ?, ?)`,
		id, name, doc.Scope, string(raw), description, now,
	); err != nil {
		return Rule{}, fmt.Errorf("保存规则初始版本失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Rule{}, fmt.Errorf("提交规则事务失败: %w", err)
	}
	return Rule{ID: id, Name: name, Document: doc, Version: 1, CreatedAt: now, UpdatedAt: now}, nil
}

func (s *Store) Update(ctx context.Context, id int64, name string, doc rule.Document, description string, expectedVersion *int) (Rule, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return Rule{}, fmt.Errorf("序列化规则文档失败: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Rule{}, fmt.Errorf("开启规则事务失败: %w", err)
	}
	defer tx.Rollback()
	query := `UPDATE rules SET name = ?, document = ?, updated_at = ?, version = version + 1 WHERE id = ? AND archived_at = ''`
	args := []any{name, string(raw), now, id}
	if expectedVersion != nil {
		query += ` AND version = ?`
		args = append(args, *expectedVersion)
	}
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return Rule{}, fmt.Errorf("更新规则失败: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Rule{}, fmt.Errorf("读取更新结果失败: %w", err)
	}
	if affected == 0 {
		var archivedAt string
		err = tx.QueryRowContext(ctx, `SELECT archived_at FROM rules WHERE id = ?`, id).Scan(&archivedAt)
		if errors.Is(err, sql.ErrNoRows) || err == nil && archivedAt != "" {
			return Rule{}, ErrNotFound
		}
		if err != nil {
			return Rule{}, fmt.Errorf("读取规则状态失败: %w", err)
		}
		if expectedVersion != nil {
			return Rule{}, ErrConflict
		}
		return Rule{}, ErrNotFound
	}
	var version int
	if err := tx.QueryRowContext(ctx, `SELECT version FROM rules WHERE id = ?`, id).Scan(&version); err != nil {
		return Rule{}, fmt.Errorf("读取规则版本失败: %w", err)
	}
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO rule_versions (rule_id, version, name, scope, document, description, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, version, name, doc.Scope, string(raw), description, now,
	); err != nil {
		return Rule{}, fmt.Errorf("保存规则新版本失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Rule{}, fmt.Errorf("提交规则事务失败: %w", err)
	}
	return s.Get(ctx, id)
}

func (s *Store) Delete(ctx context.Context, id int64) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.ExecContext(ctx, `UPDATE rules SET archived_at = ? WHERE id = ? AND archived_at = ''`, now, id)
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
		`SELECT id, name, document, version, created_at, updated_at FROM rules WHERE id = ? AND archived_at = ''`,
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
		`SELECT id, name, document, version, created_at, updated_at FROM rules WHERE archived_at = '' ORDER BY id DESC`,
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

func (s *Store) CurrentVersion(ctx context.Context, ruleID int64) (int, error) {
	var version int
	err := s.db.QueryRowContext(ctx, `SELECT version FROM rules WHERE id = ?`, ruleID).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("读取规则当前版本失败: %w", err)
	}
	return version, nil
}

func (s *Store) GetVersion(ctx context.Context, ruleID int64, version int) (RuleVersion, error) {
	row := s.db.QueryRowContext(
		ctx,
		`SELECT id, rule_id, version, name, scope, document, description, created_at
		FROM rule_versions WHERE rule_id = ? AND version = ?`,
		ruleID, version,
	)
	record, err := scanRuleVersion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return RuleVersion{}, ErrNotFound
	}
	return record, err
}

func (s *Store) ListVersions(ctx context.Context, ruleID int64) ([]RuleVersion, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, rule_id, version, name, scope, document, description, created_at
		FROM rule_versions WHERE rule_id = ? ORDER BY version DESC`,
		ruleID,
	)
	if err != nil {
		return nil, fmt.Errorf("读取规则版本列表失败: %w", err)
	}
	defer rows.Close()
	records := make([]RuleVersion, 0)
	for rows.Next() {
		record, err := scanRuleVersion(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历规则版本列表失败: %w", err)
	}
	if len(records) == 0 {
		return nil, ErrNotFound
	}
	return records, nil
}

func scanRule(scanner rowScanner) (Rule, error) {
	var (
		record Rule
		raw    string
	)
	if err := scanner.Scan(&record.ID, &record.Name, &raw, &record.Version, &record.CreatedAt, &record.UpdatedAt); err != nil {
		return Rule{}, err
	}
	if err := json.Unmarshal([]byte(raw), &record.Document); err != nil {
		return Rule{}, fmt.Errorf("解析规则文档失败: %w", err)
	}
	return record, nil
}

func scanRuleVersion(scanner rowScanner) (RuleVersion, error) {
	var (
		record RuleVersion
		raw    string
	)
	if err := scanner.Scan(
		&record.ID, &record.RuleID, &record.Version, &record.Name, &record.Scope, &raw, &record.Description, &record.CreatedAt,
	); err != nil {
		return RuleVersion{}, err
	}
	if err := json.Unmarshal([]byte(raw), &record.Document); err != nil {
		return RuleVersion{}, fmt.Errorf("解析规则版本文档失败: %w", err)
	}
	return record, nil
}
