import * as Crypto from 'expo-crypto';
import { router, useLocalSearchParams } from 'expo-router';
import { Alert, Pressable, StyleSheet, Text, View } from 'react-native';
import type { PlanSummary } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Badge } from '@/components/production';
import {
  Card,
  AppBar,
  Empty,
  ErrorBanner,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  cardShadow,
  fonts,
} from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useClosePlan, usePlanSeason } from '@/hooks/useProduction';
import { parseArea } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { planAmount } from '@/logic/livestock';
import { canWrite, dmy, isManager, seasonName } from '@/logic/production';
import { setDraft } from '@/lib/planDraft';

const tone = { draft: 'warn', in_progress: 'ok', closed: 'neutral' } as const;

/** Màu theo cây: viền trái thẻ kế hoạch và đoạn trên thanh đất đã xếp. */
const cropColors = [
  color.primary,
  color.warning,
  color.secondary,
  color.brand,
  color.textSecondary,
] as const;

function colorOf(crops: string[], name: string): string {
  const i = crops.indexOf(name);
  return cropColors[(i < 0 ? 0 : i) % cropColors.length] ?? color.primary;
}

/** Kế hoạch của một mùa vụ (FN-14 B1, AC-01): đã xếp / đất khai báo, thẻ kế hoạch, thêm kế hoạch, Chốt vụ (G4-08). */
export default function TaoVuKeHoach() {
  const { seasonId } = useLocalSearchParams<{ seasonId: string }>();
  const q = usePlanSeason(seasonId);
  const home = useHome();
  const close = useClosePlan();
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const { season: se, landTotalHa, plans } = q.data;
  const edit = canWrite(home.data?.modules, 'plan');
  const manager = isManager(home.data);
  const total = parseArea(landTotalHa) ?? 0n;
  const crops = [...new Set(plans.map((p) => p.cropName))];
  const share = (ha: string) => {
    const a = parseArea(ha) ?? 0n;
    return total > 0n ? Number((a * 1000n) / total) / 10 : 0;
  };
  const add = () => {
    setDraft({
      id: Crypto.randomUUID(),
      seasonId: se.seasonId,
      frameFrom: se.startsOn ?? se.standardStartsOn,
      frameTo: se.endsOn ?? se.standardEndsOn,
      kind: 'crop',
      variety: null,
      breed: null,
      members: [],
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
    <Screen bar={<AppBar title={vi.plan.detailTitle} sub={seasonName(se.kind, se.year)} />}>
      {close.error ? <ErrorBanner text={loginErrorText(close.error)} /> : null}
      <Card style={st.panel}>
        <View style={st.panelHead}>
          <Text style={st.placed}>
            {vi.plan.placed(formatArea(se.usedHa), formatArea(landTotalHa))}
          </Text>
          <Badge
            text={vi.plan.seasonStatus[se.status]}
            tone={se.status === 'running' ? 'ok' : 'neutral'}
          />
        </View>
        <Text style={st.sub}>
          {vi.plan.declared} · {dmy(se.startsOn ?? se.standardStartsOn)} →{' '}
          {dmy(se.endsOn ?? se.standardEndsOn)}
        </Text>
        <View style={st.use}>
          {plans.map((p) => (
            <View
              key={p.id}
              style={{
                width: `${share(p.areaHa)}%`,
                backgroundColor: colorOf(crops, p.cropName),
              }}
            />
          ))}
        </View>
      </Card>
      {plans.length === 0 ? <Empty /> : null}
      {plans.map((p) => (
        <Pressable
          key={p.id}
          accessibilityRole="button"
          onPress={() => router.push({ pathname: '/SuaVuKeHoach', params: { id: p.id } })}
          style={({ pressed }) => [
            st.plan,
            { borderLeftColor: colorOf(crops, p.cropName) },
            pressed && st.pressed,
          ]}
        >
          <View style={st.planHead}>
            <Text style={st.planTitle}>{vi.plan.planRow(p.cropName, p.varietyName)}</Text>
            <Text style={st.planHa}>{planAmount(p)}</Text>
          </View>
          <Text style={st.sub}>
            {vi.plan.planDates(dmy(p.startsOn), dmy(p.endsOn), p.processCode)}
          </Text>
          <View style={st.planMeta}>
            <Badge text={vi.plan.status[p.status]} tone={tone[p.status]} />
            <Text style={st.sub}>{vi.diary.progress(p.doneCount, p.stepCount)}</Text>
          </View>
          {p.adjustedAfterClose ? <Badge text={vi.plan.adjusted} tone="warn" /> : null}
          {p.status !== 'closed' && edit ? (
            manager ? (
              <LinkButton title={vi.plan.close} onPress={() => askClose(p)} />
            ) : (
              <Text style={st.sub}>{vi.plan.managerOnly}</Text>
            )
          ) : null}
        </Pressable>
      ))}
      {edit && !se.seasonClosed ? (
        <Pressable
          accessibilityRole="button"
          onPress={add}
          style={({ pressed }) => [st.add, pressed && { backgroundColor: color.primarySoft }]}
        >
          <Text style={st.addText}>{vi.plan.addPlan}</Text>
        </Pressable>
      ) : null}
    </Screen>
  );
}

const st = StyleSheet.create({
  panel: { gap: 6 },
  panelHead: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: space[2],
  },
  placed: { flex: 1, fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  sub: {
    fontSize: fontSize.caption,
    lineHeight: 18,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  use: {
    height: 10,
    borderRadius: 5,
    backgroundColor: color.neutralSoft,
    overflow: 'hidden',
    flexDirection: 'row',
  },
  plan: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    borderLeftWidth: 4,
    paddingVertical: 10,
    paddingHorizontal: 14,
    gap: space[1],
    ...cardShadow,
  },
  pressed: { backgroundColor: color.surfaceAlt },
  planHead: {
    flexDirection: 'row',
    alignItems: 'baseline',
    justifyContent: 'space-between',
    gap: space[2],
  },
  planTitle: { flex: 1, fontSize: 17, color: color.text, fontFamily: fonts.bold },
  planHa: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.heavy },
  planMeta: { flexDirection: 'row', alignItems: 'center', gap: space[2] },
  add: {
    minHeight: 52,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderStyle: 'dashed',
    borderColor: color.primaryBorder,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: space[3],
  },
  addText: {
    fontSize: fontSize.body,
    color: color.primary,
    fontFamily: fonts.bold,
    textAlign: 'center',
  },
});
