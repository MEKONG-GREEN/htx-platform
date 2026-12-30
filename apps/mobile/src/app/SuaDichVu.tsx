import { useLocalSearchParams } from 'expo-router';
import { ServiceForm } from '@/components/ServiceForm';
import { LoadError, Loading } from '@/components/ui';
import { useService } from '@/hooks/useSales';

/** Sửa, hủy dịch vụ (FN-20 B2, AC-02); phiếu Ghi nợ đã thu tiền thì không sửa (G6-23). */
export default function SuaDichVu() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useService(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  return <ServiceForm ticket={q.data} />;
}
