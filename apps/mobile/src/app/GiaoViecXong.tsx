import { router, useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useTask } from '@/hooks/useTask';
import { dmy } from '@/logic/production';
import { nextSteps } from '@/logic/task';

/** Giao việc xong (GiaoViecXong, FN-25 B3): người nhận được báo trong app, nhắc trước hạn 1 ngày. */
export default function GiaoViecXong() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useTask(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const t = q.data;
  return (
    <DoneView
      bar={vi.task.doneBar}
      title={vi.task.doneTitle(t.recipientName)}
      sub={vi.task.doneSub(dmy(t.dueOn), vi.task.priorityLabel[t.priority])}
      rows={[
        [vi.task.doneWork, t.title],
        [vi.task.doneResult, vi.task.resultKindLabel[t.resultKind]],
      ]}
      next={nextSteps(t)}
      primary={{ title: vi.task.toList, onPress: () => router.replace('/DSGiaoViec') }}
      secondary={{ title: vi.task.another, onPress: () => router.replace('/GiaoViec') }}
    />
  );
}
