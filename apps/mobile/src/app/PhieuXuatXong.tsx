import { router, useLocalSearchParams } from 'expo-router';
import type { Issue } from '@htx/api-client';
import { vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useIssue } from '@/hooks/useInventory';
import { money, qty } from '@/logic/inventory';
import { dmy } from '@/logic/production';

/** Xuất kho xong (FN-19 B5): tồn còn lại từng vật tư, nhắc khi dưới mức tối thiểu. Không hiện giá vốn (G5-08). */
export default function PhieuXuatXong() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useIssue(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const x = q.data;
  const first = x.lines[0];
  const low = x.stock.find((s) => s.low);
  return (
    <DoneView
      bar={vi.issue.doneBar}
      title={
        x.lines.length === 1 && first
          ? vi.issue.doneTitle(qty(first.qty), first.unit, first.materialName)
          : vi.issue.doneTitleMany(x.lines.length)
      }
      sub={vi.issue.doneSub(x.code, target(x), dmy(x.issuedOn))}
      rows={rows(x)}
      next={[
        ...x.stock.map((s) =>
          s.low && s.minQty !== null
            ? vi.issue.doneLow(s.name, qty(s.qty), s.unit, qty(s.minQty))
            : vi.issue.doneLeft(s.name, qty(s.qty), s.unit),
        ),
        ...(x.purpose === 'plan' ? [vi.issue.doneNextPlan] : []),
        ...(x.payment === 'debt' ? [vi.issue.doneNextDebt] : []),
      ]}
      primary={{ title: vi.issue.toList, onPress: () => router.replace('/DSPhieuXuat') }}
      {...(low
        ? {
            secondary: {
              title: vi.issue.receiptMore(low.name),
              onPress: () => router.replace('/PhieuNhap'),
            },
          }
        : {})}
    />
  );
}

function target(x: Issue): string {
  if (x.purpose === 'plan' && x.planName) return vi.issue.forPlan(x.planName);
  return `${vi.issue.purposeLabel[x.purpose]} · ${x.staffName}`;
}

function rows(x: Issue): [string, string][] {
  const out: [string, string][] = [];
  if (x.stepName) out.push([vi.issue.doneStep, x.stepName]);
  out.push([x.purpose === 'sale' ? vi.issue.doneBuyer : vi.issue.doneReceiver, x.staffName]);
  if (x.reason) out.push([vi.issue.reason, x.reason]);
  if (x.total !== null) out.push([vi.issue.total, money(x.total)]);
  if (x.payment) out.push([vi.issue.payment, vi.issue.paymentLabel[x.payment]]);
  return out;
}
