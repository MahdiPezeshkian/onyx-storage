package sqlstore_test

import (
	"context"
	"testing"

	"github.com/MahdiPezeshkian/onyx-storage/database"
	"github.com/MahdiPezeshkian/onyx-storage/internal/sqlstore"
	_ "modernc.org/sqlite"
)

func openBenchDB(b *testing.B) database.SQLDatabase {
	b.Helper()
	db, err := sqlstore.Open("sqlite", "file:bench.db?mode=memory&cache=shared", database.PoolConfig{
		MaxOpenConns: 1,
		MaxIdleConns: 1,
	})
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	if _, err := db.Exec(ctx, `CREATE TABLE IF NOT EXISTS t (id INTEGER PRIMARY KEY, v TEXT)`); err != nil {
		b.Fatal(err)
	}
	return db
}

func BenchmarkDatabaseExec(b *testing.B) {
	db := openBenchDB(b)
	defer db.Close()
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := db.Exec(ctx, `INSERT INTO t (v) VALUES (?)`, "x"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDatabaseQuery(b *testing.B) {
	db := openBenchDB(b)
	defer db.Close()
	ctx := context.Background()
	if _, err := db.Exec(ctx, `INSERT INTO t (v) VALUES (?)`, "seed"); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rows, err := db.Query(ctx, `SELECT id, v FROM t LIMIT 1`)
		if err != nil {
			b.Fatal(err)
		}
		for rows.Next() {
			var id int
			var v string
			_ = rows.Scan(&id, &v)
		}
		_ = rows.Close()
	}
}
