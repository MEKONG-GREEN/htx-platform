import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Alert, View } from 'react-native';
import { formatArea, formatNumber, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { FilterChips, ListCard, ListRow } from '@/components/listParts';
import { Badge } from '@/components/production';
import {
  AppBar,
  Empty,
  ErrorBanner,
  GhostButton,
  LoadError,
  Loading,
  Screen,
  Strip,
} from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useFinishHarvest, useHarvest, useHarvestPlans } from '@/hooks/useProduction';
import { loginErrorText } from '@/logic/auth';
import { harvestTitle, isLivestock, planAmount } from '@/logic/livestock';
import { batchRow, canAdjust, canWrite, dmy, isManager, qtyText } from '@/logic/production';
import { queuedText, type QueuedReason } from '@/logic/outbox';

/** Sản lượng thu hoạch (FN-16 B1): chưa chọn kế hoạch thì liệt kê kế hoạch tới bước Thu hoạch. */
export default function DSSanLuong() {
  const { planId } = useLocalSearchParams<{ planId?: string }>();
  return planId ? <PlanHarvest planId={planId} /> : <PlanList />;
}

function PlanList() {
  const q = useHarvestPlans();
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  return (
    <Screen bar={<AppBar title={vi.harvest.title} />}>
      {q.data.length === 0 ? <Empty text={vi.harvest.empty} /> : null}
      {q.data.length > 0 ? (
        <ListCard>
          {q.data.map((p, i) => (
            <ListRow
              key={p.id}
              first={i === 0}
              title={vi.plan.planRow(p.cropName, p.varietyName)}
              sub={`${planAmount(p)} · ${vi.plan.planDates(dmy(p.startsOn), dmy(p.endsOn), p.processCode)}`}
              onPress={() => router.push({ pathname: '/DSSanLuong', params: { planId: p.id } })}
            />
          ))}
        </ListCard>
      ) : null}
    </Screen>
  );
}

/** Chip đổi kế hoạch (như tab Lúa OM18 / Lúa ST25 của thiết kế); chỉ hiện khi có từ 2 kế hoạch. */
function PlanTabs({ planId }: { planId: string }) {
  const plans = useHarvestPlans();
  if (!plans.data || plans.data.length < 2) return null;
  return (
    <FilterChips
      options={plans.data.map((p) => ({
        value: p.id,
        label: vi.plan.planRow(p.cropName, p.varietyName),
      }))}
      value={planId}
      onChange={(id) => router.setParams({ planId: id })}
    />
  );
}

/** Các đợt thu của một kế hoạch, tổng sản lượng; "+ Ghi sản lượng ngày", "Kết thúc thu hoạch" (G4-10, G4-16). */
function PlanHarvest({ planId }: { planId: string }) {
  const q = useHarvest(planId);
  const home = useHome();
  const finish = useFinishHarvest();
  // Mất mạng: kết thúc thu hoạch nằm trong hàng đợi; ẩn nút để không bấm lại nhiều lần.
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const { plan: p, items, finished, harvestedHa, totalQuantity, headOut } = q.data;
  const name = vi.plan.planRow(p.cropName, p.varietyName);
  const qty = qtyText(totalQuantity, p.yieldUnit);
  const livestock = isLivestock(p);
  const t = livestock ? vi.harvest.out : vi.harvest;
  const sub = livestock
    ? vi.harvest.out.sub(
        name,
        planAmount(p),
        vi.plan.heads(formatNumber(String(headOut ?? 0))),
        qty,
      )
    : p.harvestMode === 'single'
      ? vi.harvest.sub(name, formatArea(p.areaHa), formatArea(harvestedHa), qty)
      : vi.harvest.subMulti(name, formatArea(p.areaHa), qty);
  const write = canWrite(home.data?.modules, 'diary');
  const adjust = canAdjust(p, write, isManager(home.data));
  const open = write && p.status !== 'closed' && !finished;
  const askFinish = () =>
    Alert.alert(t.finishTitle, t.finishBody, [
      { text: vi.common.cancel, style: 'cancel' },
      {
        text: t.finish,
        style: 'destructive',
        onPress: () =>
          finish.mutate(p.id, {
            onSuccess: (r) => setQueued(r.status === 'queued' ? r.reason : null),
          }),
      },
    ]);
  return (
    <Screen
      bar={<AppBar title={harvestTitle(p)} sub={sub} />}
      footer={
        open ? (
          <View style={{ gap: space[3] }}>
            <Button
              title={t.add}
              onPress={() =>
                router.push({ pathname: '/KhaiBaoSanLuong', params: { planId: p.id } })
              }
            />
            {items.length > 0 && !queued ? (
              <GhostButton title={t.finish} onPress={askFinish} />
            ) : null}
          </View>
        ) : undefined
      }
    >
      {finish.error ? <ErrorBanner text={loginErrorText(finish.error)} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      <PlanTabs planId={p.id} />
      {p.status === 'closed' ? <Strip text={vi.diary.closedNote} /> : null}
      {finished ? <Badge text={t.finished} tone="ok" /> : null}
      {items.length === 0 ? <Empty text={t.noBatch} /> : null}
      {items.length > 0 ? (
        <ListCard>
          {items.map((b, i) => (
            <ListRow
              key={b.id}
              first={i === 0}
              title={dmy(b.harvestedOn)}
              sub={batchRow(b)}
              extra={
                b.adjustedAfterClose ? <Badge text={vi.plan.adjusted} tone="warn" /> : undefined
              }
              badge={{ text: qtyText(b.quantity, b.unit), tone: 'ok' }}
              disabled={!adjust}
              onPress={() =>
                router.push({ pathname: '/SuaSanLuong', params: { planId: p.id, id: b.id } })
              }
            />
          ))}
        </ListCard>
      ) : null}
    </Screen>
  );
}
