package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	_ "github.com/MahdiPezeshkian/onyx-storage/adapters"
	"github.com/MahdiPezeshkian/onyx-storage/internal/config"
	"github.com/MahdiPezeshkian/onyx-storage/storage"
	"github.com/MahdiPezeshkian/onyx-storage/transport"
)

const versionStr = "0.2.0"

func main() {
	configPath := flag.String("config", "", "Path to configuration file")
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("onyx-storage", versionStr)
		return
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	store, err := storage.New(cfg, storage.WithServerFactory(transport.Factory()))
	if err != nil {
		log.Fatalf("storage: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("close: %v", err)
		}
	}()

	if cfg.Server.HTTP || cfg.Server.GRPC {
		if err := store.StartServer(cfg.Server); err != nil {
			log.Fatalf("server: %v", err)
		}
		if srv := store.Server(); srv != nil {
			if cfg.Server.HTTP {
				log.Printf("HTTP listening on %s", srv.HTTPAddr())
			}
			if cfg.Server.GRPC {
				log.Printf("gRPC listening on %s", srv.GRPCAddr())
			}
		}
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	log.Printf("shutting down (%s)", sig)
}
