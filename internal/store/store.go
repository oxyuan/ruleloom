package store

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/oxyuan/ruleforge/rule"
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
	Version   int
	CreatedAt string
	UpdatedAt string
}

type RuleVersion struct {
	ID          int64
	RuleID      int64
	Version     int
	Name        string
	Scope       string
	Document    rule.Document
	Description string
	CreatedAt   string
}

type MatchLog struct {
	ID              int64
	RuleID          int64
	Scope           string
	RuleName        string
	RuleVersion     int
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

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}
