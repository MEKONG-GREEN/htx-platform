## Mục đích

<!-- PR này làm gì, vì sao. Link issue/task nếu có. -->

## Thay đổi chính

-

## Cách kiểm tra

<!-- Các bước để reviewer tự chạy lại. -->

## Ảnh chụp màn hình

<!-- Bắt buộc nếu đổi giao diện mobile hoặc web. -->

## Checklist

- [ ] Đã chạy `pnpm lint && pnpm typecheck && pnpm test`
- [ ] Endpoint mới có `@RequireModule` và test "người của HTX khác không đọc/ghi được"
- [ ] Có migration mới (ghi rõ bên dưới nếu có) và không sửa migration đã merge
- [ ] Đổi API thì đã chạy `pnpm api:gen` và commit `packages/api-client`
- [ ] Chữ hiển thị nằm trong `packages/shared/src/i18n/vi.ts`, đúng chính tả
- [ ] Thêm thư viện mới thì đã nêu lý do
