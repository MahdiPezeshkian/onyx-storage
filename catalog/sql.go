package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MahdiPezeshkian/onyx-storage/database"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
)

// SQL is a dialect-aware Catalog over database.SQLDatabase.
type SQL struct {
	db      database.SQLDatabase
	dialect dialect
	table   string
}

func (s *SQL) Insert(ctx context.Context, rec Record) error {
	if rec.ObjectKey == "" {
		return storerr.Fmt(storerr.CodeInvalidKey, "catalog: object_key is required")
	}
	if rec.ID == "" {
		id, err := newID()
		if err != nil {
			return storerr.Wrap(storerr.CodeInternal, "catalog: id", err)
		}
		rec.ID = id
	}
	now := time.Now().UTC()
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = now
	}
	if rec.UpdatedAt.IsZero() {
		rec.UpdatedAt = now
	}
	meta, err := marshalMetadata(rec.Metadata)
	if err != nil {
		return err
	}

	q := fmt.Sprintf(
		`INSERT INTO %s (id, object_key, category, content_type, size, original_name, metadata, created_at, updated_at)
		 VALUES (%s, %s, %s, %s, %s, %s, %s, %s, %s)`,
		s.table,
		s.dialect.placeholder(1), s.dialect.placeholder(2), s.dialect.placeholder(3),
		s.dialect.placeholder(4), s.dialect.placeholder(5), s.dialect.placeholder(6),
		s.dialect.placeholder(7), s.dialect.placeholder(8), s.dialect.placeholder(9),
	)
	_, err = s.db.Exec(ctx, q,
		rec.ID, rec.ObjectKey, nullStr(rec.Category), nullStr(rec.ContentType),
		rec.Size, nullStr(rec.OriginalName), meta, rec.CreatedAt, rec.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return storerr.ErrAlreadyExists
		}
		return storerr.Wrap(storerr.CodeInternal, "catalog: insert", err)
	}
	return nil
}

func (s *SQL) GetByKey(ctx context.Context, objectKey string) (*Record, error) {
	q := fmt.Sprintf(
		`SELECT id, object_key, category, content_type, size, original_name, metadata, created_at, updated_at
		 FROM %s WHERE object_key = %s`,
		s.table, s.dialect.placeholder(1),
	)
	return s.scanOne(s.db.QueryRow(ctx, q, objectKey))
}

func (s *SQL) GetByID(ctx context.Context, id string) (*Record, error) {
	q := fmt.Sprintf(
		`SELECT id, object_key, category, content_type, size, original_name, metadata, created_at, updated_at
		 FROM %s WHERE id = %s`,
		s.table, s.dialect.placeholder(1),
	)
	return s.scanOne(s.db.QueryRow(ctx, q, id))
}

func (s *SQL) DeleteByKey(ctx context.Context, objectKey string) error {
	q := fmt.Sprintf(`DELETE FROM %s WHERE object_key = %s`, s.table, s.dialect.placeholder(1))
	res, err := s.db.Exec(ctx, q, objectKey)
	if err != nil {
		return storerr.Wrap(storerr.CodeInternal, "catalog: delete", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return storerr.Wrap(storerr.CodeInternal, "catalog: rows affected", err)
	}
	if n == 0 {
		return storerr.ErrNotFound
	}
	return nil
}

func (s *SQL) Search(ctx context.Context, filter SearchFilter) ([]Record, error) {
	var (
		conds []string
		args  []any
		n     = 1
	)
	add := func(cond string, val any) {
		conds = append(conds, fmt.Sprintf(cond, s.dialect.placeholder(n)))
		args = append(args, val)
		n++
	}
	if filter.Category != "" {
		add("category = %s", filter.Category)
	}
	if filter.ContentType != "" {
		add("content_type = %s", filter.ContentType)
	}
	if filter.Prefix != "" {
		add("object_key LIKE %s", filter.Prefix+"%")
	}
	if filter.CreatedFrom != nil {
		add("created_at >= %s", *filter.CreatedFrom)
	}
	if filter.CreatedTo != nil {
		add("created_at <= %s", *filter.CreatedTo)
	}

	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	q := fmt.Sprintf(
		`SELECT id, object_key, category, content_type, size, original_name, metadata, created_at, updated_at
		 FROM %s%s ORDER BY created_at DESC LIMIT %s OFFSET %s`,
		s.table, where, s.dialect.placeholder(n), s.dialect.placeholder(n+1),
	)
	args = append(args, limit, offset)

	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, storerr.Wrap(storerr.CodeInternal, "catalog: search", err)
	}
	defer rows.Close()

	var out []Record
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rec)
	}
	if err := rows.Err(); err != nil {
		return nil, storerr.Wrap(storerr.CodeInternal, "catalog: search rows", err)
	}
	return out, nil
}

type scannable interface {
	Scan(dest ...any) error
}

func (s *SQL) scanOne(row scannable) (*Record, error) {
	rec, err := scanRecord(row)
	if err != nil {
		return nil, err
	}
	return rec, nil
}

func scanRecord(row scannable) (*Record, error) {
	var (
		rec      Record
		metaJSON string
		created  any
		updated  any
	)
	if err := row.Scan(
		&rec.ID, &rec.ObjectKey, &rec.Category, &rec.ContentType, &rec.Size,
		&rec.OriginalName, &metaJSON, &created, &updated,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, storerr.ErrNotFound
		}
		return nil, storerr.Wrap(storerr.CodeInternal, "catalog: scan", err)
	}
	rec.Metadata = unmarshalMetadata(metaJSON)
	rec.CreatedAt = coerceTime(created)
	rec.UpdatedAt = coerceTime(updated)
	return &rec, nil
}

func coerceTime(v any) time.Time {
	switch t := v.(type) {
	case time.Time:
		return t.UTC()
	case []byte:
		return parseFlexibleTime(string(t))
	case string:
		return parseFlexibleTime(t)
	default:
		return time.Time{}
	}
}

func parseFlexibleTime(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999Z",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func marshalMetadata(m map[string]string) (string, error) {
	if len(m) == 0 {
		return "{}", nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "", storerr.Wrap(storerr.CodeInternal, "catalog: encode metadata", err)
	}
	return string(b), nil
}

func unmarshalMetadata(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return nil
	}
	out := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func nullStr(s string) string { return s }

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") ||
		strings.Contains(msg, "duplicate") ||
		strings.Contains(msg, "constraint")
}
