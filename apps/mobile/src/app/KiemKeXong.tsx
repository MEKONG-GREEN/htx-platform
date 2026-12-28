import { router, useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useStock, useStocktake } from '@/hooks/useInventory';
import { reasonsText } from '@/logic/inventory';
import { dmy } from '@/logic/production';

/** Lưu kiểm kê xong (FN-17 B5): số dòng đã đếm, dòng lệch, lý do; tồn kho mới hiện ngay. */
export default function KiemKeXong() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useStocktake(id);
  const stock = useStock();
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const st = q.data;
  return (
    <DoneView
      bar={vi.stocktake.doneBar}
      title={vi.stocktake.doneTitle}
      sub={vi.stocktake.sub(stock.data?.warehouseName ?? '', dmy(st.countedOn), st.createdByName)}
      rows={[
        [vi.stocktake.doneCounted, vi.stocktake.doneCountedValue(st.countedCount)],
        [vi.stocktake.doneDiff, vi.stocktake.doneDiffValue(st.diffCount)],
        [vi.stocktake.doneReasons, reasonsText(st.lines) || '-'],
      ]}
      next={vi.stocktake.doneNext(st.diffCount)}
      primary={{ title: vi.stocktake.toStock, onPress: () => router.replace('/TonVatTu') }}
      secondary={{ title: vi.stocktake.again, onPress: () => router.replace('/KiemKe') }}
    />
  );
}
