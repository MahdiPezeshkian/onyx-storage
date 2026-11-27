package grpc

// Messages mirror transport/grpc/proto/storage.proto for the JSON gRPC codec.

type FileInfoMsg struct {
	Key           string            `json:"key"`
	Name          string            `json:"name,omitempty"`
	Size          int64             `json:"size"`
	ContentType   string            `json:"content_type,omitempty"`
	ETag          string            `json:"etag,omitempty"`
	Hash          string            `json:"hash,omitempty"`
	CreatedAtUnix int64             `json:"created_at_unix,omitempty"`
	UpdatedAtUnix int64             `json:"updated_at_unix,omitempty"`
	Metadata      map[string]string `json:"metadata,omitempty"`
	CID           string            `json:"cid,omitempty"`
}

type UploadMetadata struct {
	Key         string            `json:"key"`
	ContentType string            `json:"content_type,omitempty"`
	Size        int64             `json:"size"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

type UploadFileRequest struct {
	Metadata *UploadMetadata `json:"metadata,omitempty"`
	Chunk    []byte          `json:"chunk,omitempty"`
}

type UploadFileResponse struct {
	Info *FileInfoMsg `json:"info"`
}

type DownloadFileRequest struct {
	Key string `json:"key"`
}

type DownloadFileResponse struct {
	Info  *FileInfoMsg `json:"info,omitempty"`
	Chunk []byte       `json:"chunk,omitempty"`
}

type DeleteFileRequest struct {
	Key string `json:"key"`
}

type DeleteFileResponse struct{}

type StatFileRequest struct {
	Key string `json:"key"`
}

type StatFileResponse struct {
	Info *FileInfoMsg `json:"info"`
}

type ExistsFileRequest struct {
	Key string `json:"key"`
}

type ExistsFileResponse struct {
	Exists bool `json:"exists"`
}

type HealthCheckRequest struct{}
type HealthCheckResponse struct {
	Status string `json:"status"`
}

type ReadyCheckRequest struct{}
type ReadyCheckResponse struct {
	Status string `json:"status"`
	Ready  bool   `json:"ready"`
}
