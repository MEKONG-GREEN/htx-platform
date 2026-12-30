import { useLocalSearchParams } from 'expo-router';
import { HarvestForm } from '@/components/HarvestForm';
import { LoadError, Loading } from '@/components/ui';
import { useRedo } from '@/hooks/useFailed';
import { useHarvest } from '@/hooks/useProduction';

/** Ghi sản lượng ngày (FN-16 B2, B3); trạng thái lỗi là SanLuongLoi. */
export default function KhaiBaoSanLuong() {
  const { planId, redo } = useLocalSearchParams<{ planId: string; redo?: string }>();
  const failed = useRedo(redo);
  const q = useHarvest(planId);
  if (q.isPending || !failed.ready) return <Loading />;
  if (q.isLoadingError) return <LoadError error={q.error} onRetry={() => void q.refetch()} />;
  return <HarvestForm data={q.data} redo={failed.op} />;
}
