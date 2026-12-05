import { z } from 'zod';
import { PhoneSchema } from './auth.js';

/** Diện tích (ha) truyền dạng chuỗi thập phân để không mất chính xác. */
export const DecimalStringSchema = z.string().regex(/^\d+(\.\d{1,4})?$/, 'Số không hợp lệ');

export const HouseholdSchema = z.object({
  id: z.uuid(),
  htxId: z.uuid(),
  code: z.string(),
  headName: z.string(),
  phone: z.string().nullable(),
  address: z.string().nullable(),
  landAreaHa: DecimalStringSchema,
  createdAt: z.iso.datetime(),
});
export type Household = z.infer<typeof HouseholdSchema>;

export const CreateHouseholdSchema = z.object({
  /** UUID tạo trên máy (offline-first). */
  id: z.uuid(),
  code: z.string().trim().min(1).max(30),
  headName: z.string().trim().min(1, 'Chưa nhập tên chủ hộ').max(120),
  phone: PhoneSchema.optional(),
  address: z.string().trim().max(255).optional(),
  landAreaHa: DecimalStringSchema,
});
export type CreateHousehold = z.input<typeof CreateHouseholdSchema>;

export const ListQuerySchema = z.object({
  page: z.coerce.number().int().min(1).default(1),
  pageSize: z.coerce.number().int().min(1).max(100).default(20),
  q: z.string().trim().optional(),
});
export type ListQuery = z.infer<typeof ListQuerySchema>;

export const HouseholdListSchema = z.object({
  items: z.array(HouseholdSchema),
  total: z.number().int(),
  page: z.number().int(),
  pageSize: z.number().int(),
});
export type HouseholdList = z.infer<typeof HouseholdListSchema>;
