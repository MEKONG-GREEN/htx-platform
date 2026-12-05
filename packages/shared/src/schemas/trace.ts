import { z } from 'zod';

/** Dữ liệu công khai của một lô hàng khi quét QR (/t/[code]). */
export const PublicLotSchema = z.object({
  code: z.string(),
  productName: z.string(),
  htxName: z.string(),
  harvestedAt: z.iso.datetime().nullable(),
  quantityKg: z.string(),
  steps: z.array(z.object({ name: z.string(), doneAt: z.iso.datetime() })),
});
export type PublicLot = z.infer<typeof PublicLotSchema>;
