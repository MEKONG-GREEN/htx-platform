import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  staffGet,
  staffList,
  staffParcelOptions,
  staffTeams,
  type RecordStatus,
  type StaffInput,
  type StaffProfile,
  type StatusInput,
  type Team,
  type TeamInput,
} from '@htx/api-client';
import { submit } from '@/lib/outbox';
import { cached } from '@/lib/readCache';
import { htx } from './useProduction';

/**
 * Cán bộ HTX và tổ (FN-13). Danh sách lưu bản gần nhất để mở được khi mất mạng; lưu hồ sơ cần mạng vì máy chủ kiểm
 * trùng CCCD, SĐT (G5-17), vẫn đi qua outbox với Idempotency-Key.
 */

export const useStaffList = (f: {
  q: string;
  status: RecordStatus | null;
  hamlet: string | null;
}) =>
  useQuery({
    queryKey: ['staff', 'list', f.q, f.status, f.hamlet],
    queryFn: () =>
      cached(['staff', 'list', f.q, f.status, f.hamlet], async () => {
        const params = {
          pageSize: 100,
          ...(f.q.trim() ? { q: f.q.trim() } : {}),
          ...(f.status ? { status: f.status } : {}),
          ...(f.hamlet ? { hamlet: f.hamlet } : {}),
        };
        return (await staffList(params)).data;
      }),
  });

export const useStaff = (id: string | undefined) =>
  useQuery({
    queryKey: ['staff', 'one', id],
    enabled: !!id,
    queryFn: async () => (await staffGet(id ?? '')).data,
  });

export const useStaffParcels = () =>
  useQuery({
    queryKey: ['staff', 'parcels'],
    queryFn: async () => (await staffParcelOptions()).data.items,
  });

export const useTeams = () =>
  useQuery({
    queryKey: ['staff', 'teams'],
    queryFn: () => cached(['staff', 'teams'], async () => (await staffTeams()).data.items),
  });

type Method = 'POST' | 'PUT';

function useWrite<In, Out>(
  method: Method | ((input: In) => Method),
  path: (input: In) => string,
  body: (input: In) => unknown,
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: In) =>
      submit<Out>({
        htxId: htx(),
        method: typeof method === 'function' ? method(input) : method,
        path: path(input),
        body: body(input),
      }),
    onSuccess: async () => {
      await Promise.all(
        [['staff'], ['inventory'], ['home']].map((k) => qc.invalidateQueries({ queryKey: k })),
      );
    },
  });
}

export const useCreateStaff = () =>
  useWrite<StaffInput, StaffProfile>(
    'POST',
    () => '/v1/staff',
    (b) => b,
  );

export const useUpdateStaff = () =>
  useWrite<{ id: string; body: StaffInput }, StaffProfile>(
    'PUT',
    (i) => `/v1/staff/${i.id}`,
    (i) => i.body,
  );

export const useStaffStatus = () =>
  useWrite<{ id: string; status: RecordStatus }, StaffProfile>(
    'POST',
    (i) => `/v1/staff/${i.id}/status`,
    (i) => ({ status: i.status }) satisfies StatusInput,
  );

export const useSaveTeam = () =>
  useWrite<{ id: string | null; body: TeamInput }, Team>(
    (i) => (i.id ? 'PUT' : 'POST'),
    (i) => (i.id ? `/v1/staff/teams/${i.id}` : '/v1/staff/teams'),
    (i) => i.body,
  );
