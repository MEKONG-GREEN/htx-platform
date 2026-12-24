import { useLocalSearchParams } from 'expo-router';
import { HarvestForm } from '@/components/HarvestForm';
import { LoadError, Loading } from '@/components/ui';
import { useHarvest } from '@/hooks/useProduction';

/** Ghi sản lượng ngày (FN-16 B2, B3); trạng thái lỗi là SanLuongLoi. */
export default function KhaiBaoSanLuong() {
  const { planId } = useLocalSearchParams<{ planId: string }>();
  const q = useHarvest(planId);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError error={q.error} onRetry={() => void q.refetch()} />;
  return <HarvestForm data={q.data} />;
}
