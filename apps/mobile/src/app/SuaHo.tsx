import { useLocalSearchParams } from 'expo-router';
import { StaffForm } from '@/components/StaffForm';
import { LoadError, Loading } from '@/components/ui';
import { useStaff } from '@/hooks/useStaff';

/** Sửa hồ sơ, ngừng làm việc (FN-13 luồng phụ, BR-02, BR-07). */
export default function SuaHo() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useStaff(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  return <StaffForm key={q.data.id} profile={q.data} />;
}
