import { useLocalSearchParams } from 'expo-router';
import { TaskForm } from '@/components/TaskForm';
import { LoadError, Loading } from '@/components/ui';
import { useTask } from '@/hooks/useTask';

/** Sửa, hủy việc đã giao (SuaGiaoViec, FN-25); việc đã Chờ duyệt, Đã duyệt, Đã hủy thì máy chủ chặn. */
export default function SuaGiaoViec() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useTask(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  return <TaskForm task={q.data} />;
}
