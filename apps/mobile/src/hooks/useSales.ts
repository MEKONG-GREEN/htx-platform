import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  ApiClientError,
  contractGet,
  qrLabel,
  qrList,
  salesPartners,
  salesPrices,
  salesProductOptions,
  serviceGet,
  serviceList,
  serviceMachineReport,
  serviceOptions,
  weighCandidates,
  type CancelInput,
  type CollectionInput,
  type CollectionTicket,
  type Contract,
  type ContractInput,
  type ContractTab,
  type PartnerKind,
  type PhotoInput,
  type QrLabel,
  type ReasonInput,
  type SellerSignInput,
  type ServiceInput,
  type ServiceTab,
  type ServiceTicket,
  type StepConfirmInput,
  type WeighBatch,
  type WeighBatchInput,
  type WeighPhoto,
  type WeighReviewInput,
  type WeighSample,
  type WeighSampleInput,
} from '@htx/api-client';
import { submit, submitOnline, type LocalPhoto } from '@/lib/outbox';
import { cached, offlineQuery } from '@/lib/readCache';
import { collectionOptionsRead, contractsRead } from '@/logic/reads';
import { htx } from './useProduction';

/**
 * Dịch vụ (FN-20), hợp đồng (FN-21), QR (FN-22), thu gom (FN-23), bảng giá (FN-24). Danh sách lưu bản gần nhất để xem
 * khi mất mạng; mọi thao tác ghi đi qua outbox với id tạo trên máy và Idempotency-Key.
 */

// ---------- Dịch vụ ----------

export const useServices = (q: string, tab: ServiceTab | null) =>
  useQuery({
    queryKey: ['service', 'list', q, tab],
    queryFn: () =>
      cached(
        ['service', 'list', q, tab],
        async () =>
          (
            await serviceList({
              pageSize: 100,
              ...(q.trim() ? { q: q.trim() } : {}),
              ...(tab ? { tab } : {}),
            })
          ).data,
      ),
  });

export const useService = (id: string | undefined) =>
  useQuery({
    queryKey: ['service', 'one', id],
    enabled: !!id,
    queryFn: async () => (await serviceGet(id ?? '')).data,
  });

export const useServiceOptions = () =>
  useQuery({
    queryKey: ['service', 'options'],
    queryFn: () => cached(['service', 'options'], async () => (await serviceOptions()).data),
  });

export const useMachineReport = (year: number | null) =>
  useQuery({
    queryKey: ['service', 'report', year],
    queryFn: async () => (await serviceMachineReport(year ? { year } : undefined)).data,
  });

// ---------- Hợp đồng ----------

export const useContracts = (q: string, tab: ContractTab | null) =>
  useQuery(offlineQuery(contractsRead(q, tab)));

export const useContract = (id: string | undefined) =>
  useQuery({
    queryKey: ['sales', 'contract', id],
    enabled: !!id,
    queryFn: async () => (await contractGet(id ?? '')).data,
  });

export const useProductOptions = (excludeContractId?: string) =>
  useQuery({
    queryKey: ['sales', 'products', excludeContractId ?? null],
    queryFn: async () =>
      (await salesProductOptions(excludeContractId ? { excludeContractId } : undefined)).data.items,
  });

export const usePartners = (kind: PartnerKind) =>
  useQuery({
    queryKey: ['sales', 'partners', kind],
    queryFn: async () => (await salesPartners({ kind })).data.items,
  });

// ---------- QR ----------

export const useQrList = () =>
  useQuery({
    queryKey: ['qr', 'list'],
    queryFn: () => cached(['qr', 'list'], async () => (await qrList()).data.items),
  });

export const useQrLabel = (contractId: string | undefined) =>
  useQuery({
    queryKey: ['qr', 'label', contractId],
    enabled: !!contractId,
    queryFn: async () => (await qrLabel(contractId ?? '')).data,
  });

// ---------- Thu gom ----------

/** Đọc kèm phần đang chờ gửi trên máy. */
export { useCollection, useCollections, useWeighBatch } from './usePending';

export const useCollectionOptions = () => useQuery(offlineQuery(collectionOptionsRead()));

export const useWeighCandidates = (enabled: boolean) =>
  useQuery({
    queryKey: ['sales', 'weigh-candidates'],
    enabled,
    queryFn: async () => (await weighCandidates()).data.items,
  });

// ---------- Bảng giá ----------

export const usePrices = () =>
  useQuery({
    queryKey: ['sales', 'prices'],
    queryFn: () => cached(['sales', 'prices'], async () => (await salesPrices()).data),
  });

// ---------- Ghi ----------

type Method = 'POST' | 'PUT';

const ALL = [['service'], ['sales'], ['qr'], ['inventory'], ['staff'], ['home']];

function useWrite<In, Out>(
  method: Method,
  path: (input: In) => string,
  body: (input: In) => unknown,
  photo?: (input: In) => LocalPhoto | undefined,
  replaces?: (input: In) => string | undefined,
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: In) =>
      submit<Out>({
        htxId: htx(),
        method,
        path: path(input),
        body: body(input),
        photo: photo?.(input),
        replaces: replaces?.(input),
      }),
    onSuccess: async () => {
      await Promise.all(ALL.map((k) => qc.invalidateQueries({ queryKey: k })));
    },
    // Dữ liệu trên máy chủ đã khác bản đang xem (người khác ghi trước, lô đã đủ cuộn): tải lại để hiện bản máy chủ.
    onError: async (err) => {
      if (err instanceof ApiClientError && err.status === 409)
        await Promise.all(ALL.map((k) => qc.invalidateQueries({ queryKey: k })));
    },
  });
}

export const useCreateService = () =>
  useWrite<ServiceInput, ServiceTicket>(
    'POST',
    () => '/v1/services',
    (b) => b,
  );

export const useUpdateService = () =>
  useWrite<ServiceInput, ServiceTicket>(
    'PUT',
    (b) => `/v1/services/${b.id}`,
    (b) => b,
  );

export const useCancelService = () =>
  useWrite<{ id: string; body: CancelInput }, ServiceTicket>(
    'POST',
    (i) => `/v1/services/${i.id}/cancel`,
    (i) => i.body,
  );

export const useCreateContract = () =>
  useWrite<ContractInput, Contract>(
    'POST',
    () => '/v1/sales/contracts',
    (b) => b,
  );

export const useUpdateContract = () =>
  useWrite<ContractInput, Contract>(
    'PUT',
    (b) => `/v1/sales/contracts/${b.id}`,
    (b) => b,
  );

export const useSignContract = () =>
  useWrite<{ id: string; body: SellerSignInput }, Contract>(
    'POST',
    (i) => `/v1/sales/contracts/${i.id}/sign`,
    (i) => i.body,
  );

const useContractAction = (action: 'resend' | 'complete') =>
  useWrite<{ id: string; body: ReasonInput }, Contract>(
    'POST',
    (i) => `/v1/sales/contracts/${i.id}/${action}`,
    (i) => i.body,
  );

export const useResendContract = () => useContractAction('resend');
export const useCompleteContract = () => useContractAction('complete');

export const useCancelContract = () =>
  useWrite<{ id: string; body: CancelInput }, Contract>(
    'POST',
    (i) => `/v1/sales/contracts/${i.id}/cancel`,
    (i) => i.body,
  );

export const useCreateQr = () =>
  useWrite<{ contractId: string }, QrLabel>(
    'POST',
    (i) => `/v1/qr/contracts/${i.contractId}`,
    () => ({}),
  );

export const useCreateCollection = () =>
  useWrite<{ body: CollectionInput; replaces?: string | undefined }, CollectionTicket>(
    'POST',
    () => '/v1/sales/collections',
    (i) => i.body,
    undefined,
    (i) => i.replaces,
  );

export const useConfirmStep = () =>
  useWrite<{ id: string; no: number; body: StepConfirmInput }, CollectionTicket>(
    'POST',
    (i) => `/v1/sales/collections/${i.id}/steps/${i.no}`,
    (i) => i.body,
  );

/** Lập phiếu cân chỉ làm khi có mạng (submitOnline). `key`: giữ nguyên khi gửi lại đúng nội dung cũ. */
export function useCreateBatch() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ key, body }: { key: string; body: WeighBatchInput }) =>
      submitOnline<WeighBatch>(
        { htxId: htx(), method: 'POST', path: '/v1/sales/weigh-batches', body },
        key,
      ),
    onSettled: async () => {
      await Promise.all(ALL.map((k) => qc.invalidateQueries({ queryKey: k })));
    },
  });
}

export const useAddSample = () =>
  useWrite<{ batchId: string; body: WeighSampleInput; photo: LocalPhoto }, WeighSample>(
    'POST',
    (i) => `/v1/sales/weigh-batches/${i.batchId}/samples`,
    (i) => i.body,
    (i) => i.photo,
  );

export const useAddBatchPhoto = () =>
  useWrite<{ batchId: string; body: PhotoInput; photo: LocalPhoto }, WeighPhoto>(
    'POST',
    (i) => `/v1/sales/weigh-batches/${i.batchId}/photos`,
    (i) => i.body,
    (i) => i.photo,
  );

export const useReviewBatch = () =>
  useWrite<{ batchId: string; body: WeighReviewInput }, WeighBatch>(
    'POST',
    (i) => `/v1/sales/weigh-batches/${i.batchId}/review`,
    (i) => i.body,
  );
