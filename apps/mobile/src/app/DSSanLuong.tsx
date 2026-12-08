import { router, useLocalSearchParams } from 'expo-router';
import { Alert, Pressable, Text, View } from 'react-native';
import { formatArea, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Badge, s } from '@/components/production';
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
import { batchRow, canAdjust, canWrite, dmy, isManager, qtyText } from '@/logic/production';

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
      {q.data.map((p) => (
        <Pressable
          key={p.id}
          accessibilityRole="button"
          onPress={() => router.push({ pathname: '/DSSanLuong', params: { planId: p.id } })}
          style={[s.item, { gap: space[1] }]}
        >
          <Text style={s.checkLabel}>{vi.plan.planRow(p.cropName, p.varietyName)}</Text>
          <Text style={s.muted}>
            {formatArea(p.areaHa)} ·{' '}
            {vi.plan.planDates(dmy(p.startsOn), dmy(p.endsOn), p.processCode)}
          </Text>
        </Pressable>
      ))}
    </Screen>
  );
}

/** Các đợt thu của một kế hoạch, tổng sản lượng; "+ Ghi sản lượng ngày", "Kết thúc thu hoạch" cho giống thu nhiều đợt (G4-10). */
function PlanHarvest({ planId }: { planId: string }) {
  const q = useHarvest(planId);
  const home = useHome();
  const finish = useFinishHarvest();
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const { plan: p, items, finished, harvestedHa, totalQuantity } = q.data;
  const name = vi.plan.planRow(p.cropName, p.varietyName);
  const qty = qtyText(totalQuantity, p.yieldUnit);
  const write = canWrite(home.data?.modules, 'diary');
  const adjust = canAdjust(p, write, isManager(home.data));
  const open = write && p.status !== 'closed' && !finished;
  const askFinish = () =>
    Alert.alert(vi.harvest.finishTitle, vi.harvest.finishBody, [
      { text: vi.common.cancel, style: 'cancel' },
      { text: vi.harvest.finish, style: 'destructive', onPress: () => finish.mutate(p.id) },
    ]);
  return (
    <Screen
      bar={
        <AppBar
          title={vi.harvest.title}
          sub={
            p.harvestMode === 'single'
              ? vi.harvest.sub(name, formatArea(p.areaHa), formatArea(harvestedHa), qty)
              : vi.harvest.subMulti(name, formatArea(p.areaHa), qty)
          }
        />
      }
      footer={
        open ? (
          <View style={{ gap: space[2] }}>
            <Button
              title={vi.harvest.add}
              onPress={() =>
                router.push({ pathname: '/KhaiBaoSanLuong', params: { planId: p.id } })
              }
            />
            {p.harvestMode === 'multiple' && items.length > 0 ? (
              <GhostButton title={vi.harvest.finish} onPress={askFinish} />
            ) : null}
          </View>
        ) : undefined
      }
    >
      {finish.error ? <ErrorBanner text={loginErrorText(finish.error)} /> : null}
      {p.status === 'closed' ? <Strip text={vi.diary.closedNote} /> : null}
      {finished ? <Badge text={vi.harvest.finished} tone="ok" /> : null}
      {items.length === 0 ? <Empty text={vi.harvest.noBatch} /> : null}
      {items.map((b) => (
        <Pressable
          key={b.id}
          accessibilityRole="button"
          disabled={!adjust}
          onPress={() =>
            router.push({ pathname: '/SuaSanLuong', params: { planId: p.id, id: b.id } })
          }
          style={[s.item, { gap: space[1] }]}
        >
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.strong}>{dmy(b.harvestedOn)}</Text>
            <Text style={s.strong}>{qtyText(b.quantity, b.unit)}</Text>
          </View>
          <Text style={s.muted}>{batchRow(b)}</Text>
          {b.adjustedAfterClose ? <Badge text={vi.plan.adjusted} tone="warn" /> : null}
        </Pressable>
      ))}
    </Screen>
  );
}
