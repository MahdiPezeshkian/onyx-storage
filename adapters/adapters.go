// Package adapters blank-imports built-in providers so their Register
// functions run. Import this package once from cmd or application main:
//
//	import _ "github.com/MahdiPezeshkian/onyx-storage/adapters"
package adapters

import (
	_ "github.com/MahdiPezeshkian/onyx-storage/adapters/local"
	_ "github.com/MahdiPezeshkian/onyx-storage/adapters/minio"
	_ "github.com/MahdiPezeshkian/onyx-storage/adapters/mysql"
	_ "github.com/MahdiPezeshkian/onyx-storage/adapters/postgres"
	_ "github.com/MahdiPezeshkian/onyx-storage/adapters/s3"
	_ "github.com/MahdiPezeshkian/onyx-storage/adapters/sqlite"
	_ "github.com/MahdiPezeshkian/onyx-storage/adapters/sqlserver"
)
