# apps/mobile

Expo SDK 58 + Expo Router. Expo đổi API mỗi SDK: tra https://docs.expo.dev/versions/v58.0.0/ trước khi dùng API Expo/EAS.

- Thêm thư viện native bằng `npx expo install <pkg>` để lấy đúng phiên bản theo SDK.
- Module native không có trong Expo Go thì nạp có kiểm (mẫu src/lib/speech.ts + src/components/VoiceCapture.tsx), không import thẳng. Build, phát hành: docs/mobile-build.md.
- Route trong src/app (mỗi file là một màn); component, hook, lib để ngoài src/app.
- Màn hình chỉ hiển thị; logic trong src/hooks; gọi API qua @htx/api-client (đã cấu hình ở src/app/_layout.tsx).
- Ghi dữ liệu: `enqueue()` trong src/lib/outbox.ts, không gọi API ghi trực tiếp.
- Ngoại lệ gọi API trực tiếp, không qua outbox: đăng nhập, làm mới token, quên mật khẩu, đổi mật khẩu (chỉ làm khi có mạng, cần kết quả ngay); upload-url và uploaded của ảnh trong src/lib/photos.ts (có hàng đợi photo_queue riêng, gọi lại nhiều lần vẫn an toàn). Lập phiếu cân dùng `submitOnline()` trong src/lib/outbox.ts (cần mã lô, cuộn mẫu máy chủ cấp mới làm tiếp được): vẫn có Idempotency-Key, gửi sau các mục đang chờ; mất mạng thì báo ngay, không xếp hàng.
- Token lưu trong SecureStore (src/lib/session.ts).
- Màu, cỡ chữ, bo góc từ @htx/ui-tokens; vùng chạm tối thiểu `size.touchTarget` (44px), chữ tối thiểu 14px.
- Logic thuần (không import react-native) đặt trong src/logic, test bằng vitest: `pnpm --filter @htx/mobile test`.
- Tên màn (file trong src/app, component) theo tên artboard thiết kế: Main, ChonVaiTro, TrangChu, KhaiBaoHTX…
- Kiểm tra: `pnpm --filter @htx/mobile typecheck`, `pnpm --filter @htx/mobile test` và `pnpm --filter @htx/mobile export:check` (bundle Metro).
