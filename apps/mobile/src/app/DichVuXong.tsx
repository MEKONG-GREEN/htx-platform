import { router, useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useService, useServices } from '@/hooks/useSales';
import { money, qty } from '@/logic/inventory';
import { dm, dmy, seasonName } from '@/logic/production';
import { serviceName } from '@/logic/sales';

/** Lưu dịch vụ xong (DichVuXong, FN-20 B3–B4): lịch máy, thông báo cán bộ, tiền vào sổ vụ. */
export default function DichVuXong() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useService(id);
  const list = useServices('', null);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const t = q.data;
  const season = list.data?.season
    ? seasonName(list.data.season.kind, list.data.season.year)
    : null;
  const next: string[] = [];
  if (t.kind === 'material' && t.materialName) next.push(vi.service.nextStock(t.materialName));
  else if (t.machineSource === 'own' && t.machineTypeName) {
    next.push(vi.service.nextMachine(t.machineTypeName, dm(t.workOn)));
  }
  if (t.staffId) next.push(vi.service.nextNotify);
  if (season) next.push(vi.service.nextBooks(season));
  return (
    <DoneView
      bar={vi.service.doneBar}
      title={vi.service.doneTitle(serviceName(t))}
      sub={vi.service.doneSub(t.code, dmy(t.workOn))}
      rows={[
        [vi.service.doneRecipient, t.recipientName],
        [
          vi.service.doneWork,
          t.kind === 'material'
            ? `${dm(t.workOn)} · ${qty(t.qty ?? '0')} ${t.materialUnit ?? ''}`
            : vi.service.doneWorkValue(dm(t.workOn), t.workDays ? qty(t.workDays) : null),
        ],
        [vi.service.doneAmount, vi.service.doneAmountValue(money(t.amount), t.payment === 'debt')],
      ]}
      next={next}
      primary={{ title: vi.service.toList, onPress: () => router.replace('/DSDichVu') }}
      secondary={{ title: vi.service.another, onPress: () => router.replace('/PhieuDichVu') }}
    />
  );
}
