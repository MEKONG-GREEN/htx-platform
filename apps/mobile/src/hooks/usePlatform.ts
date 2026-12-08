import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  catalogListCommunes,
  catalogListLandTypes,
  catalogListProvinces,
  htxProfileGet,
  htxProfileLandAreaHistory,
  htxProfileListParcels,
  htxProfileTerms,
  meHome,
  notificationList,
  weatherDay,
  weatherMonth,
  type AcceptTermsInput,
  type CreateParcel,
  type HtxProfile,
  type HtxProfileInput,
  type MarkReadInput,
  type Parcel,
  type ParcelInput,
  type RecordStatus,
  type Terms,
  type UnreadCount,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import { getHtxId } from '@/lib/session';
import { submit } from '@/lib/outbox';

/** Đọc dữ liệu phần Nền tảng (HTX lấy từ phiên qua header X-Htx-Id). Ghi đi qua outbox (CLAUDE.md). */

export const useHome = () =>
  useQuery({ queryKey: ['home'], queryFn: async () => (await meHome()).data });

export const useProfile = () =>
  useQuery({ queryKey: ['htx', 'profile'], queryFn: async () => (await htxProfileGet()).data });

export const useTerms = () =>
  useQuery({ queryKey: ['htx', 'terms'], queryFn: async () => (await htxProfileTerms()).data });

export const useLandTypes = () =>
  useQuery({
    queryKey: ['catalog', 'land-types'],
    queryFn: async () => (await catalogListLandTypes()).data.items,
  });

export const useProvinces = () =>
  useQuery({
    queryKey: ['catalog', 'provinces'],
    queryFn: async () => (await catalogListProvinces()).data.items,
  });

export const useCommunes = (province: string | null) =>
  useQuery({
    queryKey: ['catalog', 'communes', province],
    enabled: province !== null && province !== '',
    queryFn: async () => (await catalogListCommunes(province ?? '')).data.items,
  });

export const useLandHistory = () =>
  useQuery({
    queryKey: ['htx', 'land-history'],
    queryFn: async () => (await htxProfileLandAreaHistory()).data.items,
  });

export const useParcels = () =>
  useQuery({
    queryKey: ['htx', 'parcels'],
    queryFn: async () => (await htxProfileListParcels()).data.items,
  });

export const useNotifications = (unreadOnly: boolean) =>
  useQuery({
    queryKey: ['notifications', unreadOnly],
    queryFn: async () => (await notificationList(unreadOnly ? { unread: true } : undefined)).data,
    // Hỏi lại mỗi 30 giây khi app đang mở để thấy việc mới giao (G7, thay cho đẩy thông báo).
    refetchInterval: 30_000,
  });

export const useWeatherMonth = (year: number, month: number) =>
  useQuery({
    queryKey: ['weather', 'month', year, month],
    queryFn: async () => (await weatherMonth({ year, month })).data,
    retry: false,
  });

export const useWeatherDay = (date: string) =>
  useQuery({
    queryKey: ['weather', 'day', date],
    queryFn: async () => (await weatherDay({ date })).data,
    retry: false,
  });

function htx(): string {
  const id = getHtxId();
  if (!id) throw new Error(vi.error.FORBIDDEN);
  return id;
}

/** Gửi ghi qua outbox rồi làm mới các truy vấn liên quan. */
function useWrite<In, Out>(
  method: 'POST' | 'PUT',
  path: (input: In) => string,
  body: (input: In) => unknown,
  keys: string[][],
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: In) =>
      submit<Out>({ htxId: htx(), method, path: path(input), body: body(input) }),
    onSuccess: async () => {
      await Promise.all(keys.map((k) => qc.invalidateQueries({ queryKey: k })));
    },
  });
}

export const useAcceptTerms = () =>
  useWrite<AcceptTermsInput, Terms>(
    'POST',
    () => '/v1/htx/terms',
    (b) => b,
    [['htx'], ['home']],
  );

export const useSaveProfile = () =>
  useWrite<HtxProfileInput, HtxProfile>(
    'PUT',
    () => '/v1/htx/profile',
    (b) => b,
    [['htx'], ['home']],
  );

export const useCreateParcel = () =>
  useWrite<CreateParcel, Parcel>(
    'POST',
    () => '/v1/htx/parcels',
    (b) => b,
    [['htx']],
  );

export const useUpdateParcel = () =>
  useWrite<{ id: string; body: ParcelInput }, Parcel>(
    'PUT',
    (i) => `/v1/htx/parcels/${i.id}`,
    (i) => i.body,
    [['htx']],
  );

export const useParcelStatus = () =>
  useWrite<{ id: string; status: RecordStatus }, Parcel>(
    'PUT',
    (i) => `/v1/htx/parcels/${i.id}/status`,
    (i) => ({ status: i.status }),
    [['htx']],
  );

export const useMarkRead = () =>
  useWrite<MarkReadInput, UnreadCount>(
    'POST',
    () => '/v1/notifications/read',
    (b) => b,
    [['notifications'], ['home']],
  );
