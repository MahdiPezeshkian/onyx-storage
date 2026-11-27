package grpc

import (
	"context"
	"io"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
	"github.com/MahdiPezeshkian/onyx-storage/internal/auth"
)

const (
	fileStorageService = "onyx.storage.v1.FileStorage"
	healthServiceName  = "onyx.storage.v1.Health"
)

type readyChecker interface {
	HealthCheck(ctx context.Context) error
	ReadyCheck(ctx context.Context) error
}

type fileService struct {
	fs   filestorage.FileStorage
	auth *auth.Authenticator
}

type healthServiceImpl struct {
	ready readyChecker
}

func registerServices(server *grpc.Server, fs filestorage.FileStorage, ready readyChecker, authenticator *auth.Authenticator) {
	fsvc := &fileService{fs: fs, auth: authenticator}
	hsvc := &healthServiceImpl{ready: ready}

	server.RegisterService(&grpc.ServiceDesc{
		ServiceName: fileStorageService,
		HandlerType: (*fileService)(nil),
		Methods: []grpc.MethodDesc{
			{MethodName: "DeleteFile", Handler: fsvc.deleteFile},
			{MethodName: "StatFile", Handler: fsvc.statFile},
			{MethodName: "ExistsFile", Handler: fsvc.existsFile},
		},
		Streams: []grpc.StreamDesc{
			{StreamName: "UploadFile", Handler: fsvc.uploadFile, ClientStreams: true},
			{StreamName: "DownloadFile", Handler: fsvc.downloadFile, ServerStreams: true},
		},
		Metadata: "onyx/storage/v1/storage.proto",
	}, fsvc)

	server.RegisterService(&grpc.ServiceDesc{
		ServiceName: healthServiceName,
		HandlerType: (*healthServiceImpl)(nil),
		Methods: []grpc.MethodDesc{
			{MethodName: "Check", Handler: hsvc.check},
			{MethodName: "Ready", Handler: hsvc.readyMethod},
		},
		Metadata: "onyx/storage/v1/storage.proto",
	}, hsvc)
}

func (s *fileService) authorize(ctx context.Context) error {
	if s.auth == nil || !s.auth.Enabled() {
		return nil
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return status.Error(codes.Unauthenticated, "missing metadata")
	}
	var authorization, apiKey string
	if vals := md.Get("authorization"); len(vals) > 0 {
		authorization = vals[0]
	}
	if vals := md.Get("x-api-key"); len(vals) > 0 {
		apiKey = vals[0]
	}
	if err := s.auth.Authorize(authorization, apiKey); err != nil {
		return status.Error(codes.Unauthenticated, "unauthorized")
	}
	return nil
}

func (s *fileService) uploadFile(_ any, stream grpc.ServerStream) error {
	ctx := stream.Context()
	if err := s.authorize(ctx); err != nil {
		return err
	}

	var first UploadFileRequest
	if err := stream.RecvMsg(&first); err != nil {
		return err
	}
	if first.Metadata == nil {
		return status.Error(codes.InvalidArgument, "first message must contain metadata")
	}
	meta := first.Metadata

	pr, pw := io.Pipe()
	errCh := make(chan error, 1)

	go func() {
		defer func() { _ = pw.Close() }()
		// Write any chunk bundled with the first message.
		if len(first.Chunk) > 0 {
			if _, err := pw.Write(first.Chunk); err != nil {
				errCh <- err
				return
			}
		}
		for {
			var req UploadFileRequest
			if err := stream.RecvMsg(&req); err != nil {
				if err == io.EOF {
					errCh <- nil
					return
				}
				_ = pw.CloseWithError(err)
				errCh <- err
				return
			}
			if req.Metadata != nil {
				err := status.Error(codes.InvalidArgument, "metadata already received")
				_ = pw.CloseWithError(err)
				errCh <- err
				return
			}
			if len(req.Chunk) == 0 {
				continue
			}
			if _, err := pw.Write(req.Chunk); err != nil {
				errCh <- err
				return
			}
		}
	}()

	size := int64(-1)
	if meta.Size > 0 {
		size = meta.Size
	}
	info, uploadErr := s.fs.Upload(ctx, filestorage.UploadInput{
		Key:         meta.Key,
		Reader:      pr,
		Size:        size,
		ContentType: meta.ContentType,
		Metadata:    meta.Metadata,
	})
	_ = pr.Close()

	recvErr := <-errCh
	if uploadErr != nil {
		return mapStatus(uploadErr)
	}
	if recvErr != nil {
		return mapStatus(recvErr)
	}
	return stream.SendMsg(&UploadFileResponse{Info: toMsg(info)})
}

func (s *fileService) downloadFile(_ any, stream grpc.ServerStream) error {
	ctx := stream.Context()
	if err := s.authorize(ctx); err != nil {
		return err
	}
	var req DownloadFileRequest
	if err := stream.RecvMsg(&req); err != nil {
		return err
	}
	obj, err := s.fs.Download(ctx, req.Key)
	if err != nil {
		return mapStatus(err)
	}
	defer obj.Reader.Close()

	if err := stream.SendMsg(&DownloadFileResponse{Info: toMsg(&obj.Info)}); err != nil {
		return err
	}

	buf := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return mapStatus(err)
		}
		n, readErr := obj.Reader.Read(buf)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			if err := stream.SendMsg(&DownloadFileResponse{Chunk: chunk}); err != nil {
				return err
			}
		}
		if readErr == io.EOF {
			return nil
		}
		if readErr != nil {
			return mapStatus(readErr)
		}
	}
}

func (s *fileService) deleteFile(_ any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
	in := new(DeleteFileRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	handler := func(ctx context.Context, req any) (any, error) {
		r := req.(*DeleteFileRequest)
		if err := s.authorize(ctx); err != nil {
			return nil, err
		}
		if err := s.fs.Delete(ctx, r.Key); err != nil {
			return nil, mapStatus(err)
		}
		return &DeleteFileResponse{}, nil
	}
	if interceptor == nil {
		return handler(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: s, FullMethod: "/" + fileStorageService + "/DeleteFile"}
	return interceptor(ctx, in, info, handler)
}

func (s *fileService) statFile(_ any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
	in := new(StatFileRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	handler := func(ctx context.Context, req any) (any, error) {
		r := req.(*StatFileRequest)
		if err := s.authorize(ctx); err != nil {
			return nil, err
		}
		info, err := s.fs.Stat(ctx, r.Key)
		if err != nil {
			return nil, mapStatus(err)
		}
		return &StatFileResponse{Info: toMsg(info)}, nil
	}
	if interceptor == nil {
		return handler(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: s, FullMethod: "/" + fileStorageService + "/StatFile"}
	return interceptor(ctx, in, info, handler)
}

func (s *fileService) existsFile(_ any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
	in := new(ExistsFileRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	handler := func(ctx context.Context, req any) (any, error) {
		r := req.(*ExistsFileRequest)
		if err := s.authorize(ctx); err != nil {
			return nil, err
		}
		ok, err := s.fs.Exists(ctx, r.Key)
		if err != nil {
			return nil, mapStatus(err)
		}
		return &ExistsFileResponse{Exists: ok}, nil
	}
	if interceptor == nil {
		return handler(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: s, FullMethod: "/" + fileStorageService + "/ExistsFile"}
	return interceptor(ctx, in, info, handler)
}

func (h *healthServiceImpl) check(_ any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
	in := new(HealthCheckRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	handler := func(ctx context.Context, req any) (any, error) {
		return &HealthCheckResponse{Status: "ok"}, nil
	}
	if interceptor == nil {
		return handler(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: h, FullMethod: "/" + healthServiceName + "/Check"}
	return interceptor(ctx, in, info, handler)
}

func (h *healthServiceImpl) readyMethod(_ any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
	in := new(ReadyCheckRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	handler := func(ctx context.Context, req any) (any, error) {
		if h.ready != nil {
			if err := h.ready.ReadyCheck(ctx); err != nil {
				return &ReadyCheckResponse{Status: "not ready", Ready: false}, nil
			}
		}
		return &ReadyCheckResponse{Status: "ready", Ready: true}, nil
	}
	if interceptor == nil {
		return handler(ctx, in)
	}
	info := &grpc.UnaryServerInfo{Server: h, FullMethod: "/" + healthServiceName + "/Ready"}
	return interceptor(ctx, in, info, handler)
}

func toMsg(info *filestorage.FileInfo) *FileInfoMsg {
	if info == nil {
		return nil
	}
	msg := &FileInfoMsg{
		Key:         info.Key,
		Name:        info.Name,
		Size:        info.Size,
		ContentType: info.ContentType,
		ETag:        info.ETag,
		Hash:        info.Hash,
		Metadata:    info.Metadata,
		CID:         info.CID,
	}
	if !info.CreatedAt.IsZero() {
		msg.CreatedAtUnix = info.CreatedAt.Unix()
	}
	if !info.UpdatedAt.IsZero() {
		msg.UpdatedAtUnix = info.UpdatedAt.Unix()
	}
	return msg
}

func mapStatus(err error) error {
	if err == nil {
		return nil
	}
	switch storerr.CodeOf(err) {
	case storerr.CodeNotFound:
		return status.Error(codes.NotFound, storerr.AsError(err).Message)
	case storerr.CodeInvalidKey, storerr.CodeInvalidConfig, storerr.CodePathTraversal, storerr.CodeFileTooLarge:
		return status.Error(codes.InvalidArgument, storerr.AsError(err).Message)
	case storerr.CodeUnauthorized:
		return status.Error(codes.Unauthenticated, "unauthorized")
	case storerr.CodeForbidden:
		return status.Error(codes.PermissionDenied, "forbidden")
	case storerr.CodeUnsupported:
		return status.Error(codes.Unimplemented, storerr.AsError(err).Message)
	default:
		return status.Error(codes.Internal, "internal error")
	}
}
