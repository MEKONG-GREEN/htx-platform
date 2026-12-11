/**
 * Refresh token bị API từ chối hẳn (sai, hết hạn, đã thu hồi, tài khoản bị khóa): chỉ khi đó mới xóa phiên. Lỗi mạng,
 * 5xx, 429 hay trang lỗi của proxy là trục trặc tạm thời; giữ refresh token để thử lại, không đăng xuất người dùng.
 */
export const refreshRejected = (status: number | null | undefined): boolean =>
  status === 400 || status === 401 || status === 403;
