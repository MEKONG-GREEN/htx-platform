import { z } from 'zod';
import { PhoneSchema } from './auth.js';

/** Diện tích (ha) truyền dạng chuỗi thập phân để không mất chính xác. */
export const DecimalStringSchema = z.string().regex(/^\d+(\.\d{1,4})?$/, 'Số không hợp lệ');

/** Hồ sơ Cán bộ HTX (BRD FN-13, ADR 0008); khác tài khoản đăng nhập. */
export const StaffProfileSchema = z.object({
  id: z.uuid(),
  htxId: z.uuid(),
  /** Mã TV-xxxx do server cấp. */
  code: z.string(),
  fullName: z.string(),
  phone: z.string().nullable(),
  nationalId: z.string().nullable(),
  hamlet: z.string().nullable(),
  cropAreaHa: DecimalStringSchema.nullable(),
  livestockAreaHa: DecimalStringSchema.nullable(),
  joinedOn: z.iso.date().nullable(),
  userId: z.uuid().nullable(),
  status: z.enum(['active', 'inactive']),
  createdAt: z.iso.datetime(),
});
export type StaffProfile = z.infer<typeof StaffProfileSchema>;

export const CreateStaffProfileSchema = z.object({
  /** UUID tạo trên máy (offline-first). */
  id: z.uuid(),
  fullName: z.string().trim().min(1, 'Chưa nhập họ tên').max(120),
  phone: PhoneSchema.optional(),
  nationalId: z
    .string()
    .regex(/^\d{12}$/, 'CCCD phải đủ 12 số')
    .optional(),
  hamlet: z.string().trim().max(120).optional(),
  /** Không bắt buộc: cán bộ văn phòng (kế toán, thủ kho) không có diện tích phụ trách. */
  cropAreaHa: DecimalStringSchema.optional(),
  livestockAreaHa: DecimalStringSchema.optional(),
  joinedOn: z.iso.date().optional(),
});
export type CreateStaffProfile = z.input<typeof CreateStaffProfileSchema>;

export const ListQuerySchema = z.object({
  page: z.coerce.number().int().min(1).default(1),
  pageSize: z.coerce.number().int().min(1).max(100).default(20),
  q: z.string().trim().optional(),
});
export type ListQuery = z.infer<typeof ListQuerySchema>;

export const StaffProfileListSchema = z.object({
  items: z.array(StaffProfileSchema),
  total: z.number().int(),
  page: z.number().int(),
  pageSize: z.number().int(),
});
export type StaffProfileList = z.infer<typeof StaffProfileListSchema>;
