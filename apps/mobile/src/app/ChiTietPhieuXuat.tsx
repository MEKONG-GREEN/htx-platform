import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { vi } from '@htx/shared';
import { CancelModal } from '@/components/CancelModal';
import { DangerZone } from '@/components/listParts';
import { AppBar, KV, LoadError, Loading, Screen, SectionLabel, Strip } from '@/components/ui';
import { useCancelIssue, useIssue } from '@/hooks/useInventory';
import { useHome } from '@/hooks/usePlatform';
import { loginErrorText } from '@/logic/auth';
import { money, qty } from '@/logic/inventory';
import { canWrite, dmy } from '@/logic/production';

/**
 * Xem, hủy phiếu xuất (FN-19; chưa có artboard): hủy ghi dòng đảo, vật tư cộng lại vào kho, phiếu ghi nợ hết nợ.
 */
export default function ChiTietPhieuXuat() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const home = useHome();
  const q = useIssue(id);
  const cancel = useCancelIssue();
  const [open, setOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const x = q.data;
  const write = canWrite(home.data?.modules, 'inventory');
  const info: [string, string][] = [
    [vi.issue.purpose, vi.issue.purposeLabel[x.purpose]],
    ...(x.planName ? [[vi.issue.plan, x.planName] as [string, string]] : []),
    ...(x.stepName ? [[vi.issue.step, x.stepName] as [string, string]] : []),
    [x.purpose === 'sale' ? vi.issue.staffBuyer : vi.issue.receiver, x.staffName],
    ...(x.reason ? [[vi.issue.reason, x.reason] as [string, string]] : []),
  ];
  const lines: [string, string][] = [
    ...x.lines.map((l): [string, string] => [
      l.materialName,
      `${qty(l.qty)} ${l.unit}${l.amount !== null ? ` · ${money(l.amount)}` : ''}`,
    ]),
    ...(x.total !== null ? [[vi.issue.total, money(x.total)] as [string, string]] : []),
    ...(x.payment
      ? [[vi.issue.payment, vi.issue.paymentLabel[x.payment]] as [string, string]]
      : []),
    ...(x.remaining !== null && x.payment === 'debt'
      ? [[vi.issue.remaining, money(x.remaining)] as [string, string]]
      : []),
  ];
  return (
    <Screen bar={<AppBar title={vi.issue.detailTitle(x.code)} sub={dmy(x.issuedOn)} />}>
      {x.cancelled ? <Strip text={vi.issue.cancelledNote(x.cancelReason ?? '')} /> : null}
      <KV rows={info} />
      <SectionLabel text={vi.issue.lines} />
      <KV rows={lines} />
      {write && !x.cancelled ? (
        <DangerZone
          note={vi.issue.cancelNote}
          title={vi.issue.cancel}
          onPress={() => setOpen(true)}
        />
      ) : null}
      {open ? (
        <CancelModal
          title={vi.issue.cancel}
          note={vi.issue.cancelNote}
          label={vi.issue.cancelReason}
          pending={cancel.isPending}
          error={error}
          onClose={() => setOpen(false)}
          onCancel={(r) =>
            cancel.mutate(
              { id: x.id, body: { reason: r } },
              {
                onError: (e) => setError(loginErrorText(e)),
                onSuccess: () => {
                  setOpen(false);
                  router.replace('/DSPhieuXuat');
                },
              },
            )
          }
        />
      ) : null}
    </Screen>
  );
}
