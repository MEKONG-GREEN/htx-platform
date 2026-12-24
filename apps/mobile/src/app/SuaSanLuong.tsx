import { useLocalSearchParams } from 'expo-router';
import { HarvestForm } from '@/components/HarvestForm';
import { Empty, LoadError, Loading } from '@/components/ui';
import { useHarvest } from '@/hooks/useProduction';

/** Sửa hoặc xóa sản lượng một ngày (FN-16 luồng phụ). */
export default function SuaSanLuong() {
  const { planId, id, review } = useLocalSearchParams<{
    planId: string;
    id: string;
    review?: string;
  }>();
  const q = useHarvest(planId);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError error={q.error} onRetry={() => void q.refetch()} />;
  const batch = q.data.items.find((b) => b.id === id);
  if (!batch) return <Empty />;
  return <HarvestForm key={batch.id} data={q.data} batch={batch} reviewId={review} />;
}
