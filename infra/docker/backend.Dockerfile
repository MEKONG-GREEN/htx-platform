# Build từ gốc repo: docker build -f infra/docker/backend.Dockerfile -t htx-backend .
# Image chứa binary api (mặc định), migrate và seed; chạy migration: docker run --rm <image> migrate
FROM golang:1.26 AS build
WORKDIR /src
# Tải toolchain theo go.mod và thư viện trước, để cache khi chỉ đổi code.
COPY apps/backend/go.mod apps/backend/go.sum ./
RUN go mod download
COPY apps/backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/api ./cmd/migrate ./cmd/seed

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /usr/local/bin/
ENV APP_ENV=production API_PORT=4000
EXPOSE 4000
USER nonroot:nonroot
HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=5 CMD ["api", "healthcheck"]
CMD ["api"]
