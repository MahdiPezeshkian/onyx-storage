package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/MahdiPezeshkian/onyx-storage/client"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
)

func main() {
	addr := os.Getenv("ONYX_STORAGE_ADDR")
	if addr == "" {
		addr = "http://127.0.0.1:8080"
	}

	c, err := client.New(client.Config{
		Address: addr,
		APIKey:  os.Getenv("ONYX_API_KEY"),
	})
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	if err := c.Health(ctx); err != nil {
		log.Fatalf("health: %v", err)
	}

	content := []byte("remote hello")
	info, err := c.Files().Upload(ctx, filestorage.UploadInput{
		Key:         "remote/hello.txt",
		Reader:      bytes.NewReader(content),
		Size:        int64(len(content)),
		ContentType: "text/plain",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("uploaded %s\n", info.Key)

	obj, err := c.Files().Download(ctx, "remote/hello.txt")
	if err != nil {
		log.Fatal(err)
	}
	defer obj.Reader.Close()
	got, _ := io.ReadAll(obj.Reader)
	fmt.Printf("downloaded: %s\n", got)
}
