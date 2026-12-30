import { router, useLocalSearchParams } from 'expo-router';
import { formatArea, vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useQrLabel } from '@/hooks/useSales';
import { qty } from '@/logic/inventory';
import { seasonName } from '@/logic/production';

/** Tạo mã QR xong (LoQRXong, FN-22 B3). */
export default function LoQRXong() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useQrLabel(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const l = q.data;
  return (
    <DoneView
      bar={vi.qr.doneBar}
      title={vi.qr.doneTitle(l.contractCode)}
      sub={vi.qr.doneSub(l.productName, qty(l.qty), l.unit, l.buyerName)}
      rows={[
        [vi.qr.code, l.code],
        [vi.qr.origin, vi.qr.originValue(l.planName, seasonName(l.seasonKind, l.seasonYear))],
        [vi.qr.area, vi.qr.areaValue(l.address ?? null, formatArea(l.areaHa), null)],
        [vi.qr.supplier, l.htxName],
      ]}
      next={[vi.qr.nextContent, vi.qr.nextPrint(l.buyerName), vi.qr.nextScan]}
      primary={{
        title: vi.qr.viewPrint,
        onPress: () => router.replace({ pathname: '/TemQR', params: { id: l.contractId } }),
      }}
      secondary={{ title: vi.contract.toList, onPress: () => router.replace('/DSLoQR') }}
    />
  );
}
