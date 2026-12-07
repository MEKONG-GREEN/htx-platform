## Mục đích

<!-- PR này làm gì, vì sao. Link issue/task nếu có. -->

## Thay đổi chính

-

## Cách kiểm tra

<!-- Các bước để reviewer tự chạy lại. -->

## Ảnh chụp màn hình

<!-- Bắt buộc nếu đổi giao diện mobile hoặc web. -->

## Checklist

- [ ] Đã chạy `pnpm lint && pnpm typecheck && pnpm test` (TS) và/hoặc `gofmt -l`, `go vet`, `golangci-lint run`, `go test -race ./...` (Go)
- [ ] Endpoint mới khai module + mức quyền và có test "người của HTX khác không đọc/ghi được"
- [ ] Có migration mới (ghi rõ bên dưới nếu có) và không sửa migration đã merge
- [ ] Đổi API thì đã sửa `openapi.yaml`, chạy `go generate` và `pnpm api:gen`, commit code sinh
- [ ] Không thêm tính năng vào `apps/api`, `apps/worker` (NestJS đóng băng)
- [ ] Chữ hiển thị nằm trong `packages/shared/src/i18n/vi.ts`, đúng chính tả
- [ ] Thêm thư viện mới thì đã nêu lý do
