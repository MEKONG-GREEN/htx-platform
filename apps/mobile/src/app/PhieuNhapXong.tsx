import { router, useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useReceipt, useStock } from '@/hooks/useInventory';
import { money, qty, receiptDoneNext } from '@/logic/inventory';
import { dmy } from '@/logic/production';

/** Lưu phiếu nhập xong (FN-18 B5): nhà cung cấp, vật tư, tổng tiền, tồn mới từng vật tư. */
export default function PhieuNhapXong() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useReceipt(id);
  const stock = useStock();
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  return (
    <DoneView
      bar={vi.receipt.doneBar}
      title={vi.receipt.doneTitle(r.code)}
      sub={vi.receipt.sub(stock.data?.warehouseName ?? '', dmy(r.receivedOn))}
      rows={[
        [vi.receipt.doneSupplier, r.supplierName ?? '-'],
        [
          vi.receipt.doneMaterials,
          r.lines.map((l) => `${l.materialName} ${qty(l.qty)} ${l.unit}`).join(' · '),
        ],
        [vi.receipt.doneTotal, money(r.total)],
      ]}
      next={receiptDoneNext(r)}
      primary={{ title: vi.receipt.toList, onPress: () => router.replace('/DSPhieuNhap') }}
      secondary={{ title: vi.receipt.toStock, onPress: () => router.replace('/TonVatTu') }}
    />
  );
}
