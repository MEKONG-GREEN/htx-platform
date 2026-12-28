import { useLocalSearchParams } from 'expo-router';
import { ContractForm } from '@/components/ContractForm';
import { LoadError, Loading } from '@/components/ui';
import { useContract } from '@/hooks/useSales';

/** Sửa, hủy, xác nhận đã giao đủ hợp đồng (FN-21 B3, AC-03, BR-06, G6-07, G6-09). */
export default function SuaDonBan() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useContract(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  return <ContractForm contract={q.data} />;
}
