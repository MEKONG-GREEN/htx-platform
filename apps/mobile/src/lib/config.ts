/**
 * Địa chỉ API Go (đường /v1/...). Trên điện thoại thật đặt EXPO_PUBLIC_API_URL=http://<IP máy dev>:4000 trong .env;
 * bản chạy với staging: EXPO_PUBLIC_API_URL=https://demo-htx.mekonggreen.vn.
 */
export const API_URL = process.env.EXPO_PUBLIC_API_URL ?? 'http://localhost:4000';
