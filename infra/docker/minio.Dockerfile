# Kho ảnh MinIO, build từ mã nguồn: nhà phát hành không còn cấp image dựng sẵn (README của github.com/minio/minio).
# Build từ gốc repo: docker build -f infra/docker/minio.Dockerfile -t htx-minio .
FROM golang:1.26-alpine AS build
# Commit của bản RELEASE.2025-10-15T17-29-55Z (Go không nhận tag dạng này); go kiểm mã nguồn bằng checksum database.
ARG MINIO_VERSION=v0.0.0-20251015172955-9e49d5e7a648
RUN CGO_ENABLED=0 go install -trimpath -ldflags="-s -w" "github.com/minio/minio@${MINIO_VERSION}"

FROM alpine:3.22
RUN addgroup -S -g 1000 minio && adduser -S -u 1000 -G minio minio && install -d -o minio -g minio /data
COPY --from=build /go/bin/minio /usr/local/bin/minio
USER minio:minio
# Tắt trang quản trị và việc tự hỏi bản mới.
ENV MINIO_BROWSER=off MINIO_UPDATE=off
EXPOSE 9000
VOLUME /data
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=6 CMD ["wget", "-qO/dev/null", "http://127.0.0.1:9000/minio/health/live"]
# Thư mục cấp một trong /data là bucket: tạo sẵn bucket MINIO_BUCKET (chạy lại an toàn), luôn riêng tư.
CMD ["sh", "-c", "mkdir -p \"/data/${MINIO_BUCKET:?thiếu MINIO_BUCKET}\" && exec minio server --address :9000 /data"]
