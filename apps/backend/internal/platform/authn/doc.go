// Package authn là phần xác thực dùng chung: băm mật khẩu Argon2id (chuỗi PHC), ký và kiểm access token
// (JWT HS256), sinh refresh token, chuẩn hóa số điện thoại và middleware bắt buộc đăng nhập.
//
// Phân quyền theo HTX và module (3 lớp) nằm ở package access; module auth dùng package này để cấp token.
package authn
