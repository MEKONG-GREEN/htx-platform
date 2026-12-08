import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  collectionGet,
  collectionList,
  collectionOptions,
  contractGet,
  contractList,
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
  weighGet,
  type CancelInput,
  type CollectionInput,
  type CollectionStatus,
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
import { submit } from '@/lib/outbox';
import { cached } from '@/lib/readCache';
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
  useQuery({
    queryKey: ['sales', 'contracts', q, tab],
    queryFn: () =>
      cached(
        ['sales', 'contracts', q, tab],
        async () =>
          (
            await contractList({
              pageSize: 100,
              ...(q.trim() ? { q: q.trim() } : {}),
              ...(tab ? { tab } : {}),
            })
          ).data,
      ),
  });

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

export const useCollections = (q: string, tab: CollectionStatus | null) =>
  useQuery({
    queryKey: ['sales', 'collections', q, tab],
    queryFn: () =>
      cached(
        ['sales', 'collections', q, tab],
        async () =>
          (
            await collectionList({
              pageSize: 100,
              ...(q.trim() ? { q: q.trim() } : {}),
              ...(tab ? { tab } : {}),
            })
          ).data,
      ),
  });

export const useCollection = (id: string | undefined) =>
  useQuery({
    queryKey: ['sales', 'collection', id],
    enabled: !!id,
    queryFn: async () => (await collectionGet(id ?? '')).data,
  });

export const useCollectionOptions = () =>
  useQuery({
    queryKey: ['sales', 'collection-options'],
    queryFn: async () => (await collectionOptions()).data,
  });

export const useWeighCandidates = (enabled: boolean) =>
  useQuery({
    queryKey: ['sales', 'weigh-candidates'],
    enabled,
    queryFn: async () => (await weighCandidates()).data.items,
  });

export const useWeighBatch = (id: string | undefined) =>
  useQuery({
    queryKey: ['sales', 'weigh', id],
    enabled: !!id,
    queryFn: async () => (await weighGet(id ?? '')).data,
  });

// ---------- Bảng giá ----------

export const usePrices = () =>
  useQuery({
    queryKey: ['sales', 'prices'],
    queryFn: () => cached(['sales', 'prices'], async () => (await salesPrices()).data),
  });

// ---------- Ghi ----------

type Method = 'POST' | 'PUT';

function useWrite<In, Out>(
  method: Method,
  path: (input: In) => string,
  body: (input: In) => unknown,
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: In) =>
      submit<Out>({ htxId: htx(), method, path: path(input), body: body(input) }),
    onSuccess: async () => {
      await Promise.all(
        [['service'], ['sales'], ['qr'], ['inventory'], ['staff'], ['home']].map((k) =>
          qc.invalidateQueries({ queryKey: k }),
        ),
      );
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
  useWrite<CollectionInput, CollectionTicket>(
    'POST',
    () => '/v1/sales/collections',
    (b) => b,
  );

export const useConfirmStep = () =>
  useWrite<{ id: string; no: number; body: StepConfirmInput }, CollectionTicket>(
    'POST',
    (i) => `/v1/sales/collections/${i.id}/steps/${i.no}`,
    (i) => i.body,
  );

export const useCreateBatch = () =>
  useWrite<WeighBatchInput, WeighBatch>(
    'POST',
    () => '/v1/sales/weigh-batches',
    (b) => b,
  );

export const useAddSample = () =>
  useWrite<{ batchId: string; body: WeighSampleInput }, WeighSample>(
    'POST',
    (i) => `/v1/sales/weigh-batches/${i.batchId}/samples`,
    (i) => i.body,
  );

export const useAddBatchPhoto = () =>
  useWrite<{ batchId: string; body: PhotoInput }, WeighPhoto>(
    'POST',
    (i) => `/v1/sales/weigh-batches/${i.batchId}/photos`,
    (i) => i.body,
  );

export const useReviewBatch = () =>
  useWrite<{ batchId: string; body: WeighReviewInput }, WeighBatch>(
    'POST',
    (i) => `/v1/sales/weigh-batches/${i.batchId}/review`,
    (i) => i.body,
  );
