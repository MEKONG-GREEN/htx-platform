import { router, useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useContract } from '@/hooks/useSales';
import { money, qty } from '@/logic/inventory';
import { dmy, isManager } from '@/logic/production';

/** Lưu hợp đồng xong (DonBanXong, FN-21 B2): Chờ ký, link ký gửi email bên mua, đại diện HTX ký trên app. */
export default function DonBanXong() {
  const { id, edit } = useLocalSearchParams<{ id: string; edit?: string }>();
  const home = useHome();
  const q = useContract(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const c = q.data;
  const rows: [string, string][] = [
    [vi.contract.doneProduct, `${c.productName} · ${qty(c.qty)} ${c.unit}`],
    [vi.contract.doneValue, money(c.amount)],
  ];
  if (c.distributorName) rows.push([vi.contract.doneDistributor, c.distributorName]);
  rows.push([
    vi.contract.doneDeliver,
    vi.contract.deliverValue(dmy(c.deliverFrom).slice(0, 5), dmy(c.deliverTo)),
  ]);
  return (
    <DoneView
      bar={vi.contract.doneBar}
      title={edit ? vi.contract.doneTitleEdit(c.code) : vi.contract.doneTitle(c.code)}
      sub={vi.contract.doneSub(vi.contract.status[c.status], c.buyerName)}
      rows={rows}
      next={[vi.contract.nextLink(c.buyerName), vi.contract.nextSign, vi.contract.nextQr]}
      primary={
        isManager(home.data) && c.status === 'pending'
          ? {
              title: vi.contract.signNow,
              onPress: () => router.replace({ pathname: '/KyHopDong', params: { id: c.id } }),
            }
          : { title: vi.contract.toList, onPress: () => router.replace('/DSSanPham') }
      }
      {...(isManager(home.data) && c.status === 'pending'
        ? { secondary: { title: vi.contract.toList, onPress: () => router.replace('/DSSanPham') } }
        : {})}
    />
  );
}
