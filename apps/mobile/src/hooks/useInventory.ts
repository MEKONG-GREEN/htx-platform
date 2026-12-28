import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  catalogListMaterials,
  inventoryConsumption,
  inventoryOverview,
  inventoryPlanOptions,
  inventoryStaffDebt,
  inventoryStaffOptions,
  inventorySuppliers,
  issueGet,
  issueList,
  receiptGet,
  receiptList,
  stocktakeGet,
  type CancelInput,
  type DebtKind,
  type Issue,
  type IssueInput,
  type IssuePurpose,
  type MinStockInput,
  type PaymentInput,
  type Receipt,
  type ReceiptInput,
  type ReceiptTab,
  type StockItem,
  type Stocktake,
  type StocktakeCreate,
  type StocktakeInput,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import { failedItems, flush, submit, type WriteInput } from '@/lib/outbox';
import { receiptOwner, uploadPending } from '@/lib/photos';
import { cached } from '@/lib/readCache';
import { photoIdOf } from '@/logic/outboxRefs';
import { htx } from './useProduction';

/**
 * Kho vật tư (FN-17..19). Tồn kho, danh sách phiếu lưu bản gần nhất để xem khi mất mạng; lập phiếu, kiểm kê cần mạng
 * vì máy chủ kiểm tồn trong transaction (G5-17), vẫn đi qua outbox với Idempotency-Key (id phiếu tạo trên máy).
 */

export const useStock = () =>
  useQuery({
    queryKey: ['inventory', 'overview'],
    queryFn: () => cached(['inventory', 'overview'], async () => (await inventoryOverview()).data),
  });

/** Vật tư đang hiện trong danh mục (chọn ở dòng phiếu). */
export const useStockMaterials = () =>
  useQuery({
    queryKey: ['inventory', 'materials'],
    queryFn: () =>
      cached(['inventory', 'materials'], async () =>
        (await catalogListMaterials()).data.items.filter((m) => !m.hidden),
      ),
  });

export const useSuppliers = () =>
  useQuery({
    queryKey: ['inventory', 'suppliers'],
    queryFn: async () => (await inventorySuppliers()).data.items,
  });

export const useStaffOptions = () =>
  useQuery({
    queryKey: ['inventory', 'staff-options'],
    queryFn: async () => (await inventoryStaffOptions()).data.items,
  });

export const usePlanOptions = (includeClosed = false) =>
  useQuery({
    queryKey: ['inventory', 'plan-options', includeClosed],
    queryFn: async () =>
      (await inventoryPlanOptions(includeClosed ? { includeClosed } : undefined)).data.items,
  });

export const useConsumption = (planId: string | null) =>
  useQuery({
    queryKey: ['inventory', 'consumption', planId],
    enabled: !!planId,
    queryFn: async () => (await inventoryConsumption({ planId: planId ?? '' })).data,
  });

export const useReceipts = (q: string, source: ReceiptTab | null) =>
  useQuery({
    queryKey: ['inventory', 'receipts', q, source],
    queryFn: () =>
      cached(
        ['inventory', 'receipts', q, source],
        async () =>
          (
            await receiptList({
              pageSize: 100,
              ...(q.trim() ? { q: q.trim() } : {}),
              ...(source ? { source } : {}),
            })
          ).data,
      ),
  });

export const useReceipt = (id: string | undefined) =>
  useQuery({
    queryKey: ['inventory', 'receipt', id],
    enabled: !!id,
    queryFn: async () => (await receiptGet(id ?? '')).data,
  });

export const useIssues = (q: string, purpose: IssuePurpose | null) =>
  useQuery({
    queryKey: ['inventory', 'issues', q, purpose],
    queryFn: () =>
      cached(
        ['inventory', 'issues', q, purpose],
        async () =>
          (
            await issueList({
              pageSize: 100,
              ...(q.trim() ? { q: q.trim() } : {}),
              ...(purpose ? { purpose } : {}),
            })
          ).data,
      ),
  });

export const useIssue = (id: string | undefined) =>
  useQuery({
    queryKey: ['inventory', 'issue', id],
    enabled: !!id,
    queryFn: async () => (await issueGet(id ?? '')).data,
  });

export const useStaffDebt = (staffId: string | undefined, enabled: boolean) =>
  useQuery({
    queryKey: ['inventory', 'debt', staffId],
    enabled: !!staffId && enabled,
    queryFn: async () => (await inventoryStaffDebt({ staffId: staffId ?? '' })).data,
  });

export const useStocktake = (id: string | undefined) =>
  useQuery({
    queryKey: ['inventory', 'stocktake', id],
    enabled: !!id,
    queryFn: async () => (await stocktakeGet(id ?? '')).data,
  });

type Method = 'POST' | 'PUT';

function useWrite<In, Out>(
  method: Method,
  path: (input: In) => string,
  body: (input: In) => unknown,
  followUps?: (input: In) => readonly WriteInput[],
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: In) =>
      submit<Out>(
        { htxId: htx(), method, path: path(input), body: body(input) },
        { followUps: followUps?.(input) ?? [] },
      ),
    onSuccess: async () => {
      await Promise.all(
        [['inventory'], ['staff'], ['home']].map((k) => qc.invalidateQueries({ queryKey: k })),
      );
    },
  });
}

export const useSetMinimum = () =>
  useWrite<{ materialId: string; body: MinStockInput }, StockItem>(
    'PUT',
    (i) => `/v1/inventory/minimums/${i.materialId}`,
    (i) => i.body,
  );

/** Ảnh hóa đơn vừa chụp, chưa khai báo với máy chủ. */
export interface InvoicePhoto {
  id: string;
  uri: string;
  takenAt?: string;
}

interface ReceiptWrite {
  id: string;
  body: ReceiptInput;
  photos: readonly InvoicePhoto[];
}

/** Ảnh hóa đơn lưu cùng lúc với phiếu: tắt app khi phiếu đang gửi cũng không mất ảnh. */
const invoicePhotos = ({ id, photos }: ReceiptWrite): WriteInput[] =>
  photos.map((p) => ({
    htxId: htx(),
    method: 'POST',
    path: `/v1/inventory/receipts/${id}/photos`,
    body: { id: p.id, ...(p.takenAt ? { takenAt: p.takenAt } : {}) },
    photo: { id: p.id, owner: receiptOwner(id), uri: p.uri },
  }));

export const useCreateReceipt = () =>
  useWrite<ReceiptWrite, Receipt>(
    'POST',
    () => '/v1/inventory/receipts',
    (i) => i.body,
    invoicePhotos,
  );

export const useUpdateReceipt = () =>
  useWrite<ReceiptWrite, Receipt>(
    'PUT',
    (i) => `/v1/inventory/receipts/${i.id}`,
    (i) => i.body,
    invoicePhotos,
  );

/**
 * Phiếu vừa gửi xong: gửi luôn các ảnh đi theo. Trả lý do của từng ảnh bị từ chối; ảnh chưa gửi được vì mạng thì nằm
 * trong hàng đợi, useOutboxSync gửi sau.
 */
export function useSendInvoicePhotos() {
  const qc = useQueryClient();
  return async (photos: readonly InvoicePhoto[]): Promise<string[]> => {
    if (photos.length === 0) return [];
    try {
      await flush();
      void uploadPending().catch(() => undefined);
      await qc.invalidateQueries({ queryKey: ['inventory'] });
      const ids = new Set(photos.map((p) => p.id));
      return (await failedItems())
        .filter((x) => ids.has(photoIdOf(x) ?? ''))
        .map((x) => x.lastError ?? vi.error.INTERNAL_ERROR);
    } catch {
      // Lỗi SQLite: phiếu đã lưu, ảnh vẫn nằm trong hàng đợi, lần đồng bộ sau gửi tiếp.
      return [];
    }
  };
}

export const useCancelReceipt = () =>
  useWrite<{ id: string; body: CancelInput }, Receipt>(
    'POST',
    (i) => `/v1/inventory/receipts/${i.id}/cancel`,
    (i) => i.body,
  );

export const useCreateIssue = () =>
  useWrite<IssueInput, Issue>(
    'POST',
    () => '/v1/inventory/issues',
    (b) => b,
  );

export const useCancelIssue = () =>
  useWrite<{ id: string; body: CancelInput }, Issue>(
    'POST',
    (i) => `/v1/inventory/issues/${i.id}/cancel`,
    (i) => i.body,
  );

/** Ghi đã thu: khoản nợ phiếu xuất bán vật tư hoặc dịch vụ thuê máy (FN-13 BR-03, FN-20 BR-03). */
export const usePay = () =>
  useWrite<{ kind: DebtKind; id: string; body: PaymentInput }, unknown>(
    'POST',
    (i) =>
      i.kind === 'service'
        ? `/v1/services/${i.id}/payments`
        : `/v1/inventory/issues/${i.id}/payments`,
    (i) => i.body,
  );

export const useOpenStocktake = () =>
  useWrite<StocktakeCreate, Stocktake>(
    'POST',
    () => '/v1/inventory/stocktakes',
    (b) => b,
  );

export const useSaveStocktake = () =>
  useWrite<{ id: string; body: StocktakeInput }, Stocktake>(
    'PUT',
    (i) => `/v1/inventory/stocktakes/${i.id}`,
    (i) => i.body,
  );
