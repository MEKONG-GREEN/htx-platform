import { useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import { ReceiptForm } from '@/components/ReceiptForm';
import { AppBar, KV, LoadError, Loading, Screen, SectionLabel, Strip } from '@/components/ui';
import { useReceipt } from '@/hooks/useInventory';
import { useHome } from '@/hooks/usePlatform';
import { expiryText, money, qty } from '@/logic/inventory';
import { canWrite, dmy } from '@/logic/production';

/** Sửa, hủy phiếu nhập (FN-18 luồng phụ, BR-03): bắt buộc "Vì sao sửa?", tính lại tồn bằng dòng đảo. */
export default function SuaPhieuNhap() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const home = useHome();
  const q = useReceipt(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  if (!r.cancelled && canWrite(home.data?.modules, 'inventory'))
    return <ReceiptForm key={r.id} receipt={r} />;
  // Phiếu đã hủy hoặc chỉ có quyền xem: hiện nội dung, không sửa.
  return (
    <Screen
      bar={<AppBar title={vi.receipt.title} sub={vi.receipt.sub(r.code, dmy(r.receivedOn))} />}
    >
      {r.cancelled ? <Strip text={vi.receipt.cancelledNote(r.cancelReason ?? '')} /> : null}
      <KV
        rows={[
          [vi.receipt.source, vi.receipt.sourceLabel[r.source]],
          [vi.receipt.supplier, r.supplierName ?? '-'],
        ]}
      />
      <SectionLabel text={vi.receipt.lines} />
      <KV
        rows={[
          ...r.lines.map((l): [string, string] => [
            l.materialName,
            vi.receipt.lineSummary(
              qty(l.qty),
              l.unit,
              BigInt(l.unitPrice) > 0n ? money(l.unitPrice) : null,
              l.lotNo,
              l.expiry ? expiryText(l.expiry) : null,
            ),
          ]),
          [vi.receipt.total, money(r.total)],
        ]}
      />
    </Screen>
  );
}
