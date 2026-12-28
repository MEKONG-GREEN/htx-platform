import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import type { SeasonKind } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Icon } from '@/components/icons';
import { Badge } from '@/components/production';
import {
  AppBar,
  Card,
  Empty,
  LoadError,
  Loading,
  Screen,
  cardShadow,
  fonts,
} from '@/components/ui';
import { useHome, useProfile } from '@/hooks/usePlatform';
import { usePlanYear } from '@/hooks/useProduction';
import { formatThousandths, parseArea } from '@/logic/area';
import { canWrite, plansByCrop, seasonName, timelineBar } from '@/logic/production';

const tone = {
  not_planned: 'neutral',
  draft: 'warn',
  planned: 'info',
  running: 'ok',
  closed: 'neutral',
} as const;

/** Màu dải mùa vụ trên dòng thời gian (Đông Xuân xanh, Hè Thu cam, Thu Đông xanh dương). */
const kindColor: Record<SeasonKind, { bg: string; fg: string }> = {
  winter_spring: { bg: color.successSoft, fg: color.success },
  summer_autumn: { bg: color.warningSoft, fg: color.warning },
  autumn_winter: { bg: color.secondarySoft, fg: color.secondary },
  whole_year: { bg: color.neutralSoft, fg: color.textMuted },
};

/** Màu thanh theo cây (lần lượt theo thứ tự cây trên dòng thời gian). */
const cropColors = [
  color.primary,
  color.warning,
  color.secondary,
  color.brand,
  color.textSecondary,
] as const;

const pct = (v: number) => `${v * 100}%` as const;

/** Kế hoạch sản xuất năm (FN-14 B1): dòng thời gian T11–T10 theo cây, thẻ mùa vụ có trạng thái, đất đã xếp, còn trống. */
export default function KeHoachNam() {
  const [year, setYear] = useState<number | null>(null);
  const q = usePlanYear(year);
  const home = useHome();
  const profile = useProfile();
  const edit = canWrite(home.data?.modules, 'plan');
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const d = q.data;
  const total = parseArea(d.landTotalHa) ?? 0n;
  return (
    <Screen
      bar={
        <>
          <AppBar
            title={vi.plan.title}
            sub={vi.plan.sub(profile.data?.name ?? '', formatArea(d.landTotalHa))}
          />
          <ScrollView horizontal style={st.tabs} contentContainerStyle={st.tabsInner}>
            {d.years.map((y) => {
              const on = y === d.year;
              return (
                <Pressable
                  key={y}
                  accessibilityRole="tab"
                  accessibilityState={{ selected: on }}
                  onPress={() => setYear(y)}
                  style={[st.tab, on && st.tabOn]}
                >
                  <Text style={[st.tabText, on && st.tabTextOn]}>
                    {vi.catalog.season.yearLabel(y)}
                  </Text>
                </Pressable>
              );
            })}
          </ScrollView>
        </>
      }
      footer={
        edit && d.seasons.length > 0 ? (
          <Button title={vi.plan.newSeason} onPress={() => router.push('/KHBuoc1')} />
        ) : undefined
      }
    >
      <Card style={st.panel}>
        <View style={st.grid}>
          <View style={st.label} />
          <View style={st.bandTrack}>
            {d.seasons
              .filter((se) => se.kind !== 'whole_year')
              .map((se) => {
                const b = timelineBar(d.year, se.standardStartsOn, se.standardEndsOn);
                const c = kindColor[se.kind];
                return (
                  <View
                    key={se.seasonId}
                    style={[
                      st.band,
                      { left: pct(b.left), width: pct(b.width), backgroundColor: c.bg },
                    ]}
                  >
                    <Text style={[st.bandText, { color: c.fg }]} numberOfLines={1}>
                      {vi.catalog.seasonKind[se.kind]}
                    </Text>
                  </View>
                );
              })}
          </View>
        </View>
        <View style={st.grid}>
          <View style={st.label} />
          {vi.plan.months.map((m) => (
            <Text key={m} style={st.month}>
              {m}
            </Text>
          ))}
        </View>
        {plansByCrop(d.plans).map((g, i) => (
          <View key={g.crop} style={st.line}>
            <Text style={st.crop} numberOfLines={1}>
              {g.crop}
            </Text>
            <View style={st.track}>
              {vi.plan.months.slice(1).map((m, j) => (
                <View key={m} style={[st.tick, { left: pct((j + 1) / 12) }]} />
              ))}
              {g.plans.map((p) => {
                const b = timelineBar(d.year, p.startsOn, p.endsOn);
                return (
                  <View
                    key={p.id}
                    style={[
                      st.bar,
                      {
                        left: pct(b.left),
                        width: pct(b.width),
                        backgroundColor: cropColors[i % cropColors.length],
                      },
                    ]}
                  />
                );
              })}
            </View>
          </View>
        ))}
      </Card>
      {d.seasons.length === 0 ? <Empty text={vi.plan.empty} /> : null}
      {d.seasons.map((se) => {
        const used = parseArea(se.usedHa) ?? 0n;
        const free = formatThousandths(total > used ? total - used : 0n);
        return (
          <Pressable
            key={se.seasonId}
            accessibilityRole="button"
            onPress={() =>
              router.push({ pathname: '/TaoVuKeHoach', params: { seasonId: se.seasonId } })
            }
            style={({ pressed }) => [st.season, pressed && st.pressed]}
          >
            <View style={st.seasonText}>
              <Text style={st.seasonTitle}>{seasonName(se.kind, se.year)}</Text>
              <Text style={st.seasonSub}>
                {vi.plan.seasonCard(se.cropCount, formatArea(se.usedHa))} ·{' '}
                {vi.plan.freeLeft(formatArea(free))}
              </Text>
            </View>
            <Badge text={vi.plan.seasonStatus[se.status]} tone={tone[se.status]} />
            <Icon name="chevron" size={20} strokeWidth={2} color={color.textMuted} />
          </Pressable>
        );
      })}
    </Screen>
  );
}

const LABEL_W = 62;

const st = StyleSheet.create({
  tabs: {
    flexGrow: 0,
    backgroundColor: color.surface,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
  tabsInner: { gap: space[2], paddingHorizontal: space[4], paddingVertical: 10 },
  tab: {
    minHeight: size.touchTarget,
    paddingHorizontal: space[4],
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.border,
    backgroundColor: color.surface,
    justifyContent: 'center',
  },
  tabOn: { backgroundColor: color.primary, borderColor: color.primary },
  tabText: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  tabTextOn: { color: color.textOnPrimary },
  panel: { gap: 6 },
  grid: { flexDirection: 'row', alignItems: 'center' },
  label: { width: LABEL_W },
  bandTrack: { flex: 1, height: 22 },
  band: {
    position: 'absolute',
    top: 0,
    bottom: 0,
    borderRadius: 4,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: 2,
  },
  bandText: { fontSize: fontSize.chartLabel, fontFamily: fonts.heavy },
  month: {
    flex: 1,
    textAlign: 'center',
    fontSize: fontSize.chartLabel,
    color: color.textMuted,
    fontFamily: fonts.bold,
  },
  line: { flexDirection: 'row', alignItems: 'center', minHeight: 26 },
  crop: {
    width: LABEL_W,
    fontSize: fontSize.chartLabel,
    color: color.text,
    fontFamily: fonts.bold,
  },
  track: {
    flex: 1,
    height: 14,
    borderRadius: 4,
    backgroundColor: color.background,
    overflow: 'hidden',
  },
  tick: { position: 'absolute', top: 0, bottom: 0, width: 1, backgroundColor: color.divider },
  bar: { position: 'absolute', top: 0, bottom: 0, borderRadius: 4 },
  season: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    minHeight: 64,
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    paddingVertical: space[3],
    paddingHorizontal: 14,
    ...cardShadow,
  },
  pressed: { backgroundColor: color.surfaceAlt },
  seasonText: { flex: 1, gap: 2 },
  seasonTitle: { fontSize: 17, color: color.text, fontFamily: fonts.bold },
  seasonSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
});
