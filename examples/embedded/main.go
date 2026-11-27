package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"

	_ "github.com/MahdiPezeshkian/onyx-storage/adapters"
	"github.com/MahdiPezeshkian/onyx-storage/database"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
	"github.com/MahdiPezeshkian/onyx-storage/storage"
)

func main() {
	dbCfg := database.Config{
		Driver: "sqlite",
		DSN:    "file:example.db?cache=shared&mode=rwc",
		Pool:   database.DefaultPool(),
	}
	fsCfg := filestorage.Config{
		Driver: "local",
		Local:  &filestorage.LocalConfig{BasePath: "./data/files"},
	}

	store, err := storage.New(storage.Config{
		Database:    &dbCfg,
		FileStorage: &fsCfg,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()

	content := []byte("Hello, Onyx.Storage!")
	info, err := store.Files().Upload(ctx, storage.UploadInput{
		Key:         "demo/hello.txt",
		Reader:      bytes.NewReader(content),
		Size:        int64(len(content)),
		ContentType: "text/plain",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("uploaded %s (%d bytes)\n", info.Key, info.Size)

	obj, err := store.Files().Download(ctx, "demo/hello.txt")
	if err != nil {
		log.Fatal(err)
	}
	defer obj.Reader.Close()
	got, _ := io.ReadAll(obj.Reader)
	fmt.Printf("downloaded: %s\n", got)

	sqlDB, err := store.SQL()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := sqlDB.Exec(ctx, `CREATE TABLE IF NOT EXISTS notes (id INTEGER PRIMARY KEY, body TEXT)`); err != nil {
		log.Fatal(err)
	}
	if _, err := sqlDB.Exec(ctx, `INSERT INTO notes (body) VALUES (?)`, "stored via onyx-storage"); err != nil {
		log.Fatal(err)
	}
	fmt.Println("embedded example ok")
}
