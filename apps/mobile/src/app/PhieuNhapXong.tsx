import { router, useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useReceipt } from '@/hooks/useInventory';
import { money, qty } from '@/logic/inventory';

/** Lưu phiếu nhập xong (FN-18 B5): nhà cung cấp, vật tư, tổng tiền, tồn mới từng vật tư. */
export default function PhieuNhapXong() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useReceipt(id);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const stockLines = r.lines.flatMap((l) => {
    const st = r.stock.find((x) => x.materialId === l.materialId);
    return st ? [vi.receipt.doneStock(st.name, qty(st.qty), st.unit)] : [];
  });
  return (
    <DoneView
      bar={vi.receipt.doneBar}
      title={vi.receipt.doneTitle(r.code)}
      sub={vi.receipt.sourceLabel[r.source]}
      rows={[
        [vi.receipt.doneSupplier, r.supplierName ?? '-'],
        [
          vi.receipt.doneMaterials,
          r.lines.map((l) => `${l.materialName} ${qty(l.qty)} ${l.unit}`).join('\n'),
        ],
        [vi.receipt.doneTotal, money(r.total)],
      ]}
      next={[...new Set(stockLines), ...vi.receipt.doneNext]}
      primary={{ title: vi.receipt.toList, onPress: () => router.replace('/DSPhieuNhap') }}
      secondary={{ title: vi.receipt.toStock, onPress: () => router.replace('/TonVatTu') }}
    />
  );
}
