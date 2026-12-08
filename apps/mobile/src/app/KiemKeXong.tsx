import { router, useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useStocktake } from '@/hooks/useInventory';
import { reasonsText } from '@/logic/inventory';
import { dmy } from '@/logic/production';

/** Lưu kiểm kê xong (FN-17 B5): số dòng đã đếm, dòng lệch, lý do; tồn kho mới hiện ngay. */
export default function KiemKeXong() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useStocktake(id);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const st = q.data;
  return (
    <DoneView
      bar={vi.stocktake.doneBar}
      title={vi.stocktake.doneTitle}
      sub={vi.stocktake.doneSub(st.code, dmy(st.countedOn))}
      rows={[
        [vi.stocktake.doneCounted, String(st.countedCount)],
        [vi.stocktake.doneDiff, String(st.diffCount)],
        [vi.stocktake.doneReasons, reasonsText(st.lines) || '-'],
      ]}
      next={vi.stocktake.doneNext(st.diffCount)}
      primary={{ title: vi.stocktake.toStock, onPress: () => router.replace('/TonVatTu') }}
      secondary={{ title: vi.stocktake.again, onPress: () => router.replace('/KiemKe') }}
    />
  );
}
