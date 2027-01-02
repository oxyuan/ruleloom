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
			rule_id, scope, rule_name, rule_version, rule_description, data, matched, trace, trace_entries, error, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.RuleID, entry.Scope, entry.RuleName, entry.RuleVersion, entry.RuleDescription,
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
		`SELECT id, rule_id, scope, rule_name, rule_version, rule_description, data, matched, trace, trace_entries, error, created_at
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
		`SELECT id, rule_id, scope, rule_name, rule_version, rule_description, data, matched, trace, trace_entries, error, created_at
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
		&record.ID, &record.RuleID, &record.Scope, &record.RuleName, &record.RuleVersion, &record.RuleDescription,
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
