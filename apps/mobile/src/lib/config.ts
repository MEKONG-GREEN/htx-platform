/**
 * Địa chỉ API Go (đường /v1/...). Trên điện thoại thật đặt EXPO_PUBLIC_API_URL=http://<IP máy dev>:4000 trong .env;
 * bản chạy với staging: EXPO_PUBLIC_API_URL=https://demo-htx.mekonggreen.vn.
 * Bản build EAS lấy biến này từ eas.json (preview) hoặc biến môi trường EAS (production), xem docs/mobile-build.md.
 */
const configured = process.env.EXPO_PUBLIC_API_URL;

// Bản release (APK, store) không được rơi về localhost hay http: thiếu cấu hình thì dừng ngay (fail-closed).
if (!__DEV__ && !configured?.startsWith('https://')) {
  throw new Error('EXPO_PUBLIC_API_URL phải là địa chỉ https khi build bản release');
}

export const API_URL = configured ?? 'http://localhost:4000';
