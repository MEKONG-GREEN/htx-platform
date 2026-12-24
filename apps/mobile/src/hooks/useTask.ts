import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  taskGet,
  taskList,
  taskMine,
  taskOptions,
  type PhotoInput,
  type ReasonInput,
  type Task,
  type TaskInput,
  type TaskPhoto,
  type TaskResultInput,
  type TaskReviewInput,
  type TaskTab,
} from '@htx/api-client';
import { submit, type LocalPhoto } from '@/lib/outbox';
import { cached } from '@/lib/readCache';
import { htx } from './useProduction';

/**
 * Giao việc (FN-25). Danh sách lưu bản gần nhất để xem khi mất mạng; "Việc của bạn" hỏi lại mỗi 30 giây khi app
 * đang mở (G7, thay cho đẩy thông báo). Mọi thao tác ghi đi qua outbox với id tạo trên máy và Idempotency-Key.
 */

export const useTasks = (q: string, tab: TaskTab, enabled = true) =>
  useQuery({
    queryKey: ['task', 'list', q, tab],
    enabled,
    queryFn: () =>
      cached(
        ['task', 'list', q, tab],
        async () => (await taskList({ tab, ...(q.trim() ? { q: q.trim() } : {}) })).data,
      ),
  });

export const useMyTasks = (enabled = true) =>
  useQuery({
    queryKey: ['task', 'mine'],
    enabled,
    refetchInterval: 30_000,
    queryFn: () => cached(['task', 'mine'], async () => (await taskMine()).data),
  });

export const useTask = (id: string | undefined) =>
  useQuery({
    queryKey: ['task', 'one', id],
    enabled: !!id,
    queryFn: () => cached(['task', 'one', id], async () => (await taskGet(id ?? '')).data),
  });

export const useTaskOptions = () =>
  useQuery({
    queryKey: ['task', 'options'],
    queryFn: () => cached(['task', 'options'], async () => (await taskOptions()).data),
  });

type Method = 'POST' | 'PUT';

function useWrite<In, Out>(
  method: Method,
  path: (input: In) => string,
  body: (input: In) => unknown,
  photo?: (input: In) => LocalPhoto | undefined,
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
      }),
    onSuccess: async () => {
      await Promise.all(
        [['task'], ['home'], ['notifications']].map((k) => qc.invalidateQueries({ queryKey: k })),
      );
    },
  });
}

export const useCreateTask = () =>
  useWrite<TaskInput, Task>(
    'POST',
    () => '/v1/tasks',
    (b) => b,
  );

export const useUpdateTask = () =>
  useWrite<TaskInput, Task>(
    'PUT',
    (b) => `/v1/tasks/${b.id}`,
    (b) => b,
  );

export const useCancelTask = () =>
  useWrite<{ id: string; body: ReasonInput }, Task>(
    'POST',
    (i) => `/v1/tasks/${i.id}/cancel`,
    (i) => i.body,
  );

export const useReviewTask = () =>
  useWrite<{ id: string; body: TaskReviewInput }, Task>(
    'POST',
    (i) => `/v1/tasks/${i.id}/review`,
    (i) => i.body,
  );

export const useReceiveTask = () =>
  useWrite<{ id: string }, Task>(
    'POST',
    (i) => `/v1/tasks/${i.id}/receive`,
    () => ({}),
  );

export const useSubmitTask = () =>
  useWrite<{ id: string; body: TaskResultInput }, Task>(
    'POST',
    (i) => `/v1/tasks/${i.id}/submit`,
    (i) => i.body,
  );

export const useAddTaskPhoto = () =>
  useWrite<{ id: string; body: PhotoInput; photo: LocalPhoto }, TaskPhoto>(
    'POST',
    (i) => `/v1/tasks/${i.id}/photos`,
    (i) => i.body,
    (i) => i.photo,
  );
