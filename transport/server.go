// Package transport wires HTTP and gRPC servers onto the storage core.
package transport

import (
	"context"
	"fmt"
	"sync"

	"github.com/MahdiPezeshkian/onyx-storage/internal/auth"
	"github.com/MahdiPezeshkian/onyx-storage/storage"
	grpctransport "github.com/MahdiPezeshkian/onyx-storage/transport/grpc"
	httptransport "github.com/MahdiPezeshkian/onyx-storage/transport/http"
)

// Bundle manages optional HTTP and gRPC listeners.
type Bundle struct {
	http *httptransport.Server
	grpc *grpctransport.Server
	cfg  storage.ServerConfig

	mu       sync.Mutex
	started  bool
	httpAddr string
	grpcAddr string
}

// Factory returns a storage.ServerFactory that builds HTTP/gRPC transports.
func Factory() storage.ServerFactory {
	return func(s *storage.Storage, cfg storage.ServerConfig, authenticator *auth.Authenticator) (storage.Server, error) {
		b := &Bundle{cfg: cfg}
		if cfg.HTTP {
			b.http = httptransport.NewServer(s.Files(), s, cfg, authenticator)
		}
		if cfg.GRPC {
			b.grpc = grpctransport.NewServer(s.Files(), s, cfg, authenticator)
		}
		if err := b.start(); err != nil {
			_ = b.Shutdown(context.Background())
			return nil, err
		}
		return b, nil
	}
}

func (b *Bundle) start() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.started {
		return fmt.Errorf("transport: already started")
	}

	if b.http != nil {
		if err := b.http.Listen(); err != nil {
			return fmt.Errorf("http listen: %w", err)
		}
		b.httpAddr = b.http.Addr()
		go func() { _ = b.http.Serve() }()
	}
	if b.grpc != nil {
		if err := b.grpc.Listen(); err != nil {
			return fmt.Errorf("grpc listen: %w", err)
		}
		b.grpcAddr = b.grpc.Addr()
		go func() { _ = b.grpc.Serve() }()
	}
	b.started = true
	return nil
}

// Shutdown stops both transports.
func (b *Bundle) Shutdown(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.started {
		return nil
	}
	var errs []error
	if b.http != nil {
		if err := b.http.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if b.grpc != nil {
		if err := b.grpc.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	b.started = false
	if len(errs) > 0 {
		return fmt.Errorf("transport shutdown: %v", errs)
	}
	return nil
}

// HTTPAddr returns the HTTP listen address.
func (b *Bundle) HTTPAddr() string { return b.httpAddr }

// GRPCAddr returns the gRPC listen address.
func (b *Bundle) GRPCAddr() string { return b.grpcAddr }
