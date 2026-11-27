# Multi-stage build for the standalone onyx-storage service.
# Uses pure-Go SQLite (modernc) so CGO is not required.

FROM golang:1.25-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /build

COPY go.mod ./
COPY . .

RUN go mod download
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/onyx-storage ./cmd/onyx-storage

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -g 1000 -S onyx && \
    adduser -u 1000 -S onyx -G onyx && \
    mkdir -p /data/files && chown -R onyx:onyx /data

WORKDIR /app

COPY --from=builder /out/onyx-storage /app/onyx-storage
COPY config.example.yaml /app/config.yaml

USER onyx

EXPOSE 8080 9090

ENTRYPOINT ["/app/onyx-storage"]
CMD ["--config", "/app/config.yaml"]
