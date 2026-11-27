// Package s3 implements S3-compatible object storage.
package s3

import (
	"context"
	"errors"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
	"github.com/MahdiPezeshkian/onyx-storage/internal/keys"
)

func init() {
	filestorage.Register("s3", Open)
}

// Open constructs S3 storage from filestorage.Config.
func Open(cfg filestorage.Config) (filestorage.FileStorage, error) {
	if cfg.S3 == nil {
		return nil, storerr.ErrInvalidConfig
	}
	return New(cfg.S3)
}

// Storage is an S3-compatible FileStorage implementation.
type Storage struct {
	client   *s3.Client
	uploader *manager.Uploader
	bucket   string
	maxSize  int64
}

// New creates S3 storage from configuration.
func New(cfg *filestorage.S3Config) (*Storage, error) {
	if cfg == nil || cfg.Bucket == "" {
		return nil, storerr.ErrInvalidConfig
	}

	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}

	loadOpts := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(region),
	}
	if cfg.AccessKey != "" || cfg.SecretKey != "" {
		loadOpts = append(loadOpts, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		))
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(), loadOpts...)
	if err != nil {
		return nil, storerr.Wrap(storerr.CodeInvalidConfig, "s3: load config", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.UsePathStyle = cfg.PathStyle
		if cfg.Endpoint != "" {
			endpoint := cfg.Endpoint
			o.BaseEndpoint = aws.String(endpoint)
		}
	})

	maxSize := cfg.MaxUploadSize
	if maxSize <= 0 {
		maxSize = 5 * 1024 * 1024 * 1024
	}
	partSize := cfg.MultipartThreshold
	if partSize <= 0 {
		partSize = 100 * 1024 * 1024
	}

	uploader := manager.NewUploader(client, func(u *manager.Uploader) {
		u.PartSize = partSize
		u.Concurrency = 4
	})

	return &Storage{
		client:   client,
		uploader: uploader,
		bucket:   cfg.Bucket,
		maxSize:  maxSize,
	}, nil
}

func (s *Storage) Upload(ctx context.Context, input filestorage.UploadInput) (*filestorage.FileInfo, error) {
	key, err := keys.Normalize(input.Key)
	if err != nil {
		return nil, err
	}
	if input.Reader == nil {
		return nil, storerr.Fmt(storerr.CodeInvalidConfig, "s3: upload reader is nil")
	}
	if input.Size > 0 && input.Size > s.maxSize {
		return nil, storerr.ErrFileTooLarge
	}

	contentType := input.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	put := &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		Body:        input.Reader,
		ContentType: aws.String(contentType),
		Metadata:    cloneMap(input.Metadata),
	}
	if input.Size > 0 {
		put.ContentLength = aws.Int64(input.Size)
	}

	if _, err := s.uploader.Upload(ctx, put); err != nil {
		return nil, storerr.Wrap(storerr.CodeInternal, "s3: upload", err)
	}

	info, err := s.Stat(ctx, key)
	if err != nil {
		return &filestorage.FileInfo{
			Key:         key,
			Name:        keys.BaseName(key),
			Size:        input.Size,
			ContentType: contentType,
			Metadata:    cloneMap(input.Metadata),
		}, nil
	}
	return info, nil
}

func (s *Storage) Download(ctx context.Context, key string) (*filestorage.FileObject, error) {
	key, err := keys.Normalize(key)
	if err != nil {
		return nil, err
	}
	info, err := s.Stat(ctx, key)
	if err != nil {
		return nil, err
	}
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, mapNotFound(err)
	}
	return &filestorage.FileObject{Info: *info, Reader: out.Body}, nil
}

func (s *Storage) Delete(ctx context.Context, key string) error {
	key, err := keys.Normalize(key)
	if err != nil {
		return err
	}
	_, err = s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return mapNotFound(err)
	}
	return nil
}

func (s *Storage) Exists(ctx context.Context, key string) (bool, error) {
	_, err := s.Stat(ctx, key)
	if err != nil {
		if errors.Is(err, storerr.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *Storage) Stat(ctx context.Context, key string) (*filestorage.FileInfo, error) {
	key, err := keys.Normalize(key)
	if err != nil {
		return nil, err
	}
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, mapNotFound(err)
	}
	info := &filestorage.FileInfo{
		Key:         key,
		Name:        keys.BaseName(key),
		Size:        aws.ToInt64(out.ContentLength),
		ContentType: aws.ToString(out.ContentType),
		ETag:        strings.Trim(aws.ToString(out.ETag), `"`),
		CreatedAt:   aws.ToTime(out.LastModified),
		UpdatedAt:   aws.ToTime(out.LastModified),
		Metadata:    cloneMap(out.Metadata),
	}
	return info, nil
}

// Healthy implements filestorage.HealthChecker by listing with max 1 key.
func (s *Storage) Healthy(ctx context.Context) error {
	_, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(s.bucket)})
	if err != nil {
		return storerr.Wrap(storerr.CodeUnavailable, "s3: head bucket", err)
	}
	return nil
}

func mapNotFound(err error) error {
	var nsk *s3types.NoSuchKey
	var nf *s3types.NotFound
	if errors.As(err, &nsk) || errors.As(err, &nf) {
		return storerr.ErrNotFound
	}
	var apiErr interface{ ErrorCode() string }
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NotFound", "NoSuchKey", "404":
			return storerr.ErrNotFound
		}
	}
	return storerr.Wrap(storerr.CodeInternal, "s3", err)
}

func cloneMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
