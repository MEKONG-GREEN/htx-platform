import * as Crypto from 'expo-crypto';
import { router, useLocalSearchParams } from 'expo-router';
import { Alert, Pressable, Text, View } from 'react-native';
import type { PlanSummary } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Badge, Progress, s } from '@/components/production';
import {
  AppBar,
  Card,
  Empty,
  ErrorBanner,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
} from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useClosePlan, usePlanSeason } from '@/hooks/useProduction';
import { parseArea } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { canWrite, dmy, isManager, seasonName } from '@/logic/production';
import { setDraft } from '@/lib/planDraft';

const tone = { draft: 'warn', in_progress: 'ok', closed: 'neutral' } as const;

/** Kế hoạch của một mùa vụ (FN-14 B1, AC-01): đã xếp / đất khai báo, thẻ kế hoạch, thêm kế hoạch, Chốt vụ (G4-08). */
export default function TaoVuKeHoach() {
  const { seasonId } = useLocalSearchParams<{ seasonId: string }>();
  const q = usePlanSeason(seasonId);
  const home = useHome();
  const close = useClosePlan();
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const { season: se, landTotalHa, plans } = q.data;
  const edit = canWrite(home.data?.modules, 'plan');
  const manager = isManager(home.data);
  const total = parseArea(landTotalHa) ?? 0n;
  const used = parseArea(se.usedHa) ?? 0n;
  const ratio = total > 0n ? Number((used * 1000n) / total) / 1000 : 0;
  const add = () => {
    setDraft({
      id: Crypto.randomUUID(),
      seasonId: se.seasonId,
      frameFrom: se.startsOn ?? se.standardStartsOn,
      frameTo: se.endsOn ?? se.standardEndsOn,
      variety: null,
      parcels: [],
      intercrop: false,
      startsOn: se.startsOn ?? se.standardStartsOn,
      endsOn: se.endsOn ?? se.standardEndsOn,
      expectedYield: '',
      processId: null,
      copiedFromId: null,
    });
    router.push('/KHBuoc2');
  };
  const askClose = (p: PlanSummary) =>
    Alert.alert(vi.plan.closeTitle, vi.plan.closeBody(p.dueCount), [
      { text: vi.common.cancel, style: 'cancel' },
      { text: vi.plan.closeConfirm, style: 'destructive', onPress: () => close.mutate(p.id) },
    ]);
  return (
    <Screen
      bar={<AppBar title={vi.plan.detailTitle} sub={seasonName(se.kind, se.year)} />}
      footer={
        edit && !se.seasonClosed ? <Button title={vi.plan.addPlan} onPress={add} /> : undefined
      }
    >
      {close.error ? <ErrorBanner text={loginErrorText(close.error)} /> : null}
      <Card style={{ gap: space[1] }}>
        <View style={[s.row, { justifyContent: 'space-between' }]}>
          <Text style={s.strong}>
            {vi.plan.placed(formatArea(se.usedHa), formatArea(landTotalHa))}
          </Text>
          <Badge
            text={vi.plan.seasonStatus[se.status]}
            tone={se.status === 'running' ? 'ok' : 'neutral'}
          />
        </View>
        <Progress value={ratio} />
        <Text style={s.muted}>
          {vi.plan.declared} · {dmy(se.startsOn ?? se.standardStartsOn)} →{' '}
          {dmy(se.endsOn ?? se.standardEndsOn)}
        </Text>
      </Card>
      <SectionLabel text={vi.plan.title} />
      {plans.length === 0 ? <Empty /> : null}
      {plans.map((p) => (
        <Pressable
          key={p.id}
          accessibilityRole="button"
          onPress={() => router.push({ pathname: '/SuaVuKeHoach', params: { id: p.id } })}
          style={s.item}
        >
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.strong}>{vi.plan.planRow(p.cropName, p.varietyName)}</Text>
            <Badge text={vi.plan.status[p.status]} tone={tone[p.status]} />
          </View>
          <Text style={s.muted}>
            {formatArea(p.areaHa)} ·{' '}
            {vi.plan.planDates(dmy(p.startsOn), dmy(p.endsOn), p.processCode)}
          </Text>
          <Text style={s.muted}>{vi.diary.progress(p.doneCount, p.stepCount)}</Text>
          {p.adjustedAfterClose ? <Badge text={vi.plan.adjusted} tone="warn" /> : null}
          {p.status !== 'closed' && edit ? (
            manager ? (
              <LinkButton title={vi.plan.close} onPress={() => askClose(p)} />
            ) : (
              <Text style={s.muted}>{vi.plan.managerOnly}</Text>
            )
          ) : null}
        </Pressable>
      ))}
    </Screen>
  );
}
