package catalog

import (
	"context"
	"fmt"

	"github.com/MahdiPezeshkian/onyx-storage/database"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
)

const defaultTable = "onyx_files"

func (s *SQL) EnsureSchema(ctx context.Context) error {
	var stmts []string
	switch s.dialect {
	case dialectPostgres:
		stmts = []string{
			fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
				id TEXT PRIMARY KEY,
				object_key TEXT NOT NULL UNIQUE,
				category TEXT NOT NULL DEFAULT '',
				content_type TEXT NOT NULL DEFAULT '',
				size BIGINT NOT NULL DEFAULT 0,
				original_name TEXT NOT NULL DEFAULT '',
				metadata TEXT NOT NULL DEFAULT '{}',
				created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
				updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
			)`, s.table),
			fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s_category_created_idx ON %s (category, created_at DESC)`, s.table, s.table),
			fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s_content_type_idx ON %s (content_type)`, s.table, s.table),
		}
	case dialectMySQL:
		stmts = []string{
			fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
				id VARCHAR(36) PRIMARY KEY,
				object_key VARCHAR(1024) NOT NULL,
				category VARCHAR(64) NOT NULL DEFAULT '',
				content_type VARCHAR(255) NOT NULL DEFAULT '',
				size BIGINT NOT NULL DEFAULT 0,
				original_name VARCHAR(512) NOT NULL DEFAULT '',
				metadata TEXT NOT NULL,
				created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
				updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
				UNIQUE KEY %s_object_key_uidx (object_key(255)),
				KEY %s_category_created_idx (category, created_at),
				KEY %s_content_type_idx (content_type)
			)`, s.table, s.table, s.table, s.table),
		}
	case dialectSQLServer:
		stmts = []string{
			fmt.Sprintf(`IF NOT EXISTS (SELECT * FROM sys.tables WHERE name = '%s')
			CREATE TABLE %s (
				id NVARCHAR(36) PRIMARY KEY,
				object_key NVARCHAR(1024) NOT NULL UNIQUE,
				category NVARCHAR(64) NOT NULL DEFAULT '',
				content_type NVARCHAR(255) NOT NULL DEFAULT '',
				size BIGINT NOT NULL DEFAULT 0,
				original_name NVARCHAR(512) NOT NULL DEFAULT '',
				metadata NVARCHAR(MAX) NOT NULL DEFAULT '{}',
				created_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME(),
				updated_at DATETIME2 NOT NULL DEFAULT SYSUTCDATETIME()
			)`, s.table, s.table),
		}
	default: // sqlite
		stmts = []string{
			fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
				id TEXT PRIMARY KEY,
				object_key TEXT NOT NULL UNIQUE,
				category TEXT NOT NULL DEFAULT '',
				content_type TEXT NOT NULL DEFAULT '',
				size INTEGER NOT NULL DEFAULT 0,
				original_name TEXT NOT NULL DEFAULT '',
				metadata TEXT NOT NULL DEFAULT '{}',
				created_at TEXT NOT NULL DEFAULT (strftime('%%Y-%%m-%%dT%%H:%%M:%%fZ','now')),
				updated_at TEXT NOT NULL DEFAULT (strftime('%%Y-%%m-%%dT%%H:%%M:%%fZ','now'))
			)`, s.table),
			fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s_category_created_idx ON %s (category, created_at DESC)`, s.table, s.table),
			fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s_content_type_idx ON %s (content_type)`, s.table, s.table),
		}
	}

	for _, q := range stmts {
		if _, err := s.db.Exec(ctx, q); err != nil {
			return storerr.Wrap(storerr.CodeInternal, "catalog: ensure schema", err)
		}
	}
	return nil
}

// OpenSQL builds a SQL-backed catalog and migrates the schema.
func OpenSQL(ctx context.Context, db database.SQLDatabase, driver, table string) (*SQL, error) {
	if db == nil {
		return nil, storerr.Fmt(storerr.CodeInvalidConfig, "catalog: database is required")
	}
	if table == "" {
		table = defaultTable
	}
	s := &SQL{
		db:      db,
		dialect: parseDialect(driver),
		table:   table,
	}
	if err := s.EnsureSchema(ctx); err != nil {
		return nil, err
	}
	return s, nil
}
