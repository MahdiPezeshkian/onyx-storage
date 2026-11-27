package grpc

import (
	"context"
	"net"
	"strconv"
	"sync"

	"google.golang.org/grpc"

	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
	"github.com/MahdiPezeshkian/onyx-storage/internal/auth"
	"github.com/MahdiPezeshkian/onyx-storage/storage"
)

// Server is the gRPC transport over the storage core.
type Server struct {
	server   *grpc.Server
	listener net.Listener
	cfg      storage.ServerConfig
	mu       sync.Mutex
	started  bool
}

// NewServer constructs a gRPC server with registered file and health services.
func NewServer(fs filestorage.FileStorage, ready readyChecker, cfg storage.ServerConfig, authenticator *auth.Authenticator) *Server {
	opts := []grpc.ServerOption{grpc.ForceServerCodec(jsonCodec{})}
	if cfg.MaxRequestSize > 0 {
		opts = append(opts,
			grpc.MaxRecvMsgSize(int(cfg.MaxRequestSize)),
			grpc.MaxSendMsgSize(int(cfg.MaxRequestSize)),
		)
	}
	gs := grpc.NewServer(opts...)
	registerServices(gs, fs, ready, authenticator)
	return &Server{server: gs, cfg: cfg}
}

// Listen binds the TCP listener.
func (s *Server) Listen() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil {
		return nil
	}
	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.GRPCPort))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.listener = ln
	return nil
}

// Serve serves on the bound listener.
func (s *Server) Serve() error {
	if err := s.Listen(); err != nil {
		return err
	}
	s.mu.Lock()
	s.started = true
	ln := s.listener
	s.mu.Unlock()
	return s.server.Serve(ln)
}

// ListenAndServe binds and serves.
func (s *Server) ListenAndServe() error {
	if err := s.Listen(); err != nil {
		return err
	}
	return s.Serve()
}

// Shutdown gracefully stops the gRPC server.
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started && s.listener == nil {
		return nil
	}
	done := make(chan struct{})
	go func() {
		s.server.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
		s.started = false
		return nil
	case <-ctx.Done():
		s.server.Stop()
		s.started = false
		return ctx.Err()
	}
}

// Addr returns the listener address.
func (s *Server) Addr() string {
	if s.listener != nil {
		return s.listener.Addr().String()
	}
	return net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.GRPCPort))
}
