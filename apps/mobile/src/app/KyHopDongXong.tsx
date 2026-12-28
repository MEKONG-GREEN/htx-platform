import { router, useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useContract } from '@/hooks/useSales';
import { money } from '@/logic/inventory';
import { canWrite, dmy } from '@/logic/production';

/** Ký xong (KyHopDongXong, FN-21 B4–B5): đủ 2 bên thì có hiệu lực, PDF gửi email hai bên, tạo được QR. */
export default function KyHopDongXong() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const home = useHome();
  const q = useContract(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const c = q.data;
  const both = c.status === 'signed';
  const rows: [string, string][] = [
    [vi.sign.sellerRow, [home.data?.htxName, c.sellerSignerName].filter(Boolean).join(' · ')],
    [
      vi.sign.buyerRow,
      c.buyerSignerName
        ? `${c.buyerName} · ${c.buyerSignerName}`
        : `${c.buyerName} · ${vi.sign.waitingBuyer}`,
    ],
  ];
  if (c.distributorName) rows.push([vi.sign.distributor, c.distributorName]);
  rows.push([vi.sign.value, money(c.amount)]);
  const qr = both && canWrite(home.data?.modules, 'qr');
  return (
    <DoneView
      bar={vi.sign.doneBar}
      title={vi.sign.doneBar}
      sub={
        both
          ? `${vi.sign.doneBoth(c.code)} · ${c.effectiveOn ? vi.sign.effective(dmy(c.effectiveOn)) : ''}`
          : vi.sign.doneSeller(c.code)
      }
      rows={rows}
      next={both ? [vi.sign.nextPdf, vi.sign.nextQr, vi.sign.nextList] : [vi.sign.nextWait]}
      primary={
        qr
          ? { title: vi.sign.makeQr, onPress: () => router.replace('/DSLoQR') }
          : { title: vi.contract.toList, onPress: () => router.replace('/DSSanPham') }
      }
      {...(qr
        ? { secondary: { title: vi.contract.toList, onPress: () => router.replace('/DSSanPham') } }
        : {})}
    />
  );
}
