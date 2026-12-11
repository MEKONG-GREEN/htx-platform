import { z } from 'zod';
import { normalizePhone } from '../format.js';
import { MODULES, PERMISSION_LEVELS, POSITIONS, ROLES } from '../modules.js';

export const PhoneSchema = z
  .string()
  .transform(normalizePhone)
  .pipe(z.string().regex(/^0\d{9}$/, 'Số điện thoại phải đủ 10 số'));

export const LoginRequestSchema = z.object({
  phone: PhoneSchema,
  password: z.string().min(1, 'Chưa nhập mật khẩu'),
  /** Mỗi máy một id để thu hồi phiên theo máy. */
  deviceId: z.string().min(1).max(100).optional(),
});
export type LoginRequest = z.input<typeof LoginRequestSchema>;

export const RefreshRequestSchema = z.object({
  refreshToken: z.string().min(1),
});
export type RefreshRequest = z.infer<typeof RefreshRequestSchema>;

export const MembershipSchema = z.object({
  htxId: z.uuid(),
  htxName: z.string(),
  /** Số nông hộ HTX đã khai (FN-12), hiện ở ChonVaiTro. */
  householdCount: z.number().int().nullable(),
  /** Lần chọn vai trò gần nhất; có thì hiện nhãn "Lần trước" (FN-11 B1). */
  lastSelectedAt: z.string().nullable(),
  role: z.enum(ROLES),
  /** Chức vụ; null với Quản lý HTX hoặc khi chưa chọn. */
  position: z.enum(POSITIONS).nullable(),
  permissions: z.partialRecord(z.enum(MODULES), z.enum(PERMISSION_LEVELS)),
});
export type Membership = z.infer<typeof MembershipSchema>;

export const LoginResponseSchema = z.object({
  accessToken: z.string(),
  refreshToken: z.string(),
  expiresIn: z.number().int(),
  user: z.object({
    id: z.uuid(),
    fullName: z.string(),
    phone: z.string(),
    email: z.email().nullable(),
    isPlatformAdmin: z.boolean(),
    mustChangePassword: z.boolean(),
  }),
  /** Mỗi tài khoản thuộc tối đa một HTX (ADR 0008); rỗng với Admin. */
  memberships: z.array(MembershipSchema).max(1),
});
export type LoginResponse = z.infer<typeof LoginResponseSchema>;
