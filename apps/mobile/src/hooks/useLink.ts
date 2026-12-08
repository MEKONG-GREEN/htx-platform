import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  linkGet,
  linkList,
  linkOptions,
  linkView,
  type Link,
  type LinkDataType,
  type LinkDecisionInput,
  type LinkInput,
  type LinkTab,
} from '@htx/api-client';
import { submit } from '@/lib/outbox';
import { cached } from '@/lib/readCache';
import { htx } from './useProduction';

/**
 * Liên kết dữ liệu HTX (FN-26). Danh sách lưu bản gần nhất để xem khi mất mạng; gửi yêu cầu, đồng ý, từ chối đi qua
 * outbox với id tạo trên máy và Idempotency-Key. Dữ liệu HTX kia không lưu trên máy: quyền xem kiểm ở mỗi lần đọc.
 */

export const useLinks = (q: string, tab: LinkTab) =>
  useQuery({
    queryKey: ['link', 'list', q, tab],
    queryFn: () =>
      cached(
        ['link', 'list', q, tab],
        async () => (await linkList({ tab, ...(q.trim() ? { q: q.trim() } : {}) })).data,
      ),
  });

export const useLink = (id: string | undefined) =>
  useQuery({
    queryKey: ['link', 'one', id],
    enabled: !!id,
    queryFn: async () => (await linkGet(id ?? '')).data,
  });

export const useLinkOptions = () =>
  useQuery({
    queryKey: ['link', 'options'],
    queryFn: async () => (await linkOptions()).data.items,
  });

export const useLinkView = (id: string | undefined, type: LinkDataType | null) =>
  useQuery({
    queryKey: ['link', 'view', id, type],
    enabled: !!id && !!type,
    queryFn: async () => (await linkView(id ?? '', { type: type ?? 'plan_calendar' })).data,
  });

function useWrite<In>(path: (input: In) => string, body: (input: In) => unknown) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: In) =>
      submit<Link>({ htxId: htx(), method: 'POST', path: path(input), body: body(input) }),
    onSuccess: async () => {
      await Promise.all(
        [['link'], ['notifications']].map((k) => qc.invalidateQueries({ queryKey: k })),
      );
    },
  });
}

export const useCreateLink = () =>
  useWrite<LinkInput>(
    () => '/v1/links',
    (b) => b,
  );

export const useDecideLink = () =>
  useWrite<{ id: string; body: LinkDecisionInput }>(
    (i) => `/v1/links/${i.id}/decision`,
    (i) => i.body,
  );
