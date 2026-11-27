package filestorage

import (
	"sync"

	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
)

// Factory opens a file storage provider from configuration.
type Factory func(cfg Config) (FileStorage, error)

// Config is the file storage section of storage configuration.
type Config struct {
	Driver string       `yaml:"driver" json:"driver"`
	Local  *LocalConfig `yaml:"local,omitempty" json:"local,omitempty"`
	S3     *S3Config    `yaml:"s3,omitempty" json:"s3,omitempty"`
	MinIO  *S3Config    `yaml:"minio,omitempty" json:"minio,omitempty"`
}

// LocalConfig configures filesystem object storage.
type LocalConfig struct {
	BasePath      string `yaml:"base_path" json:"base_path"`
	MaxUploadSize int64  `yaml:"max_upload_size" json:"max_upload_size"` // 0 = unlimited
}

// S3Config configures S3-compatible object storage (including MinIO).
type S3Config struct {
	Endpoint           string `yaml:"endpoint" json:"endpoint"`
	Region             string `yaml:"region" json:"region"`
	Bucket             string `yaml:"bucket" json:"bucket"`
	AccessKey          string `yaml:"access_key" json:"access_key"`
	SecretKey          string `yaml:"secret_key" json:"secret_key"`
	UseTLS             bool   `yaml:"use_tls" json:"use_tls"`
	PathStyle          bool   `yaml:"path_style" json:"path_style"`
	MaxUploadSize      int64  `yaml:"max_upload_size" json:"max_upload_size"`
	MultipartThreshold int64  `yaml:"multipart_threshold" json:"multipart_threshold"`
}

var (
	regMu     sync.RWMutex
	factories = map[string]Factory{}
)

// Register adds a file storage driver factory.
func Register(name string, factory Factory) {
	regMu.Lock()
	defer regMu.Unlock()
	factories[name] = factory
}

// Open constructs a file storage provider using a registered driver.
func Open(cfg Config) (FileStorage, error) {
	if cfg.Driver == "" {
		return nil, storerr.ErrInvalidConfig
	}
	regMu.RLock()
	factory, ok := factories[cfg.Driver]
	regMu.RUnlock()
	if !ok {
		return nil, storerr.Fmt(storerr.CodeInvalidConfig, "filestorage: unknown driver %q", cfg.Driver)
	}
	return factory(cfg)
}

// Drivers returns registered file storage driver names.
func Drivers() []string {
	regMu.RLock()
	defer regMu.RUnlock()
	out := make([]string, 0, len(factories))
	for name := range factories {
		out = append(out, name)
	}
	return out
}
