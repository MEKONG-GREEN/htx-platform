# Build và phát hành app mobile

App mobile (`apps/mobile`) build bằng EAS Build. Cấu hình ở `apps/mobile/eas.json`, gồm 3 profile:

| Profile       | Dùng cho                                          | Kết quả                         | API                                  |
| ------------- | ------------------------------------------------- | ------------------------------- | ------------------------------------ |
| `development` | Nhóm dev: có đủ module native, sửa code thấy ngay | APK (Android), bản ad hoc (iOS) | Theo `.env` trên máy chạy `pnpm dev` |
| `preview`     | Người thử nội bộ, cài thẳng không qua store       | APK (Android), bản ad hoc (iOS) | `https://demo-htx.mekonggreen.vn`    |
| `production`  | Gửi lên store (Internal testing, TestFlight)      | AAB (Android), IPA (iOS)        | Biến `EXPO_PUBLIC_API_URL` trên EAS  |

## Expo Go hay dev build

Expo Go chạy được hầu hết app, trừ **Nói để điền hồ sơ**: Expo Go không có module `expo-speech-recognition`, app
báo "Máy chưa hỗ trợ nhận dạng giọng nói" và cho nhập tay. Muốn thử chức năng này thì dùng dev build.

Module native nào không có trong Expo Go thì nạp có kiểm như `src/lib/speech.ts` và `src/components/VoiceCapture.tsx`,
không import thẳng (import thẳng làm crash app trên Expo Go).

## Chuẩn bị (làm một lần)

1. Tạo tài khoản Expo cho công ty tại expo.dev, mời người trong nhóm vào.
2. Cài EAS CLI và liên kết project (lệnh `eas init` ghi `extra.eas.projectId` vào `app.json`, commit thay đổi đó):

   ```bash
   npm install -g eas-cli
   cd apps/mobile
   eas login
   eas init
   ```

3. iOS cần tài khoản Apple Developer (99 USD/năm). Bản `development` và `preview` cho iOS chỉ cài được trên máy đã
   đăng ký: `eas device:create`.

## Dev build (`development`)

Build trên EAS rồi cài APK lên điện thoại:

```bash
cd apps/mobile
eas build --platform android --profile development
```

Hoặc build ngay trên máy (cần Android Studio, cắm điện thoại bật USB debugging hoặc mở emulator):

```bash
cd apps/mobile
npx expo run:android
```

Sau đó chạy `pnpm dev` và mở app dev trên điện thoại để kết nối. Địa chỉ API lấy từ `EXPO_PUBLIC_API_URL` trong `.env`
(điện thoại thật: `http://<IP LAN của máy>:4000`, hoặc `https://demo-htx.mekonggreen.vn` để dùng server demo).

## Bản thử nội bộ (`preview`)

```bash
cd apps/mobile
eas build --platform android --profile preview
```

EAS trả link tải APK, gửi cho người thử. Bản này trỏ vào server demo, chỉ dùng dữ liệu mẫu, không nhập dữ liệu thật
của cán bộ HTX.

## Bản gửi store (`production`)

1. Đặt địa chỉ API production trên EAS (một lần, đổi khi đổi server):

   ```bash
   eas env:create --environment production --name EXPO_PUBLIC_API_URL --value https://<domain production> --visibility plaintext
   ```

   Bản release thiếu biến này hoặc dùng `http://` thì app dừng ngay khi mở (chốt chặn trong `src/lib/config.ts`),
   không âm thầm gọi `localhost`.

2. Build và gửi lên store:

   ```bash
   eas build --platform android --profile production
   eas submit --platform android --profile production
   ```

   - Android: `eas submit` đẩy lên track **Internal testing** ở trạng thái nháp, không phát hành công khai. Lần đầu
     Google Play bắt tải AAB bằng tay trên Play Console; khoá service account để `eas submit` tải lên thì lưu trên
     EAS (`eas credentials`), không commit vào repo.
   - iOS: `eas build --platform ios --profile production` rồi `eas submit --platform ios` đẩy lên TestFlight.

3. Số build (`versionCode`, `buildNumber`) do EAS tự tăng (`appVersionSource: remote`, `autoIncrement`). Phiên bản
   người dùng thấy (`version`) đổi trong `app.json`.

Các package dùng chung (`@htx/api-client`, `@htx/shared`, `@htx/ui-tokens`) dùng code đã build trong `dist/`, thư mục
này không có trong git nên EAS không nhận được. Script `eas-build-post-install` trong `apps/mobile/package.json` build
chúng trên server EAS sau bước cài thư viện; thiếu bước này thì build lỗi ở phase Bundle JavaScript.

Khoá ký app do EAS quản lý. Không commit khoá ký, tệp service account hay `.env`.
