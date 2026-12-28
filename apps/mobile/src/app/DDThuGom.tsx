import { useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize } from '@htx/ui-tokens';
import { Columns, Hero, Legend, Note, Panel, SeasonChips } from '@/components/charts';
import { Badge } from '@/components/production';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, LoadError, Loading, Strip, fonts } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useReportSeasons, useStrawReport } from '@/hooks/useReport';
import {
  maxOf,
  num,
  pctCount,
  pctOf,
  seasonLabel,
  share,
  staffLabel,
  weekLabel,
} from '@/logic/report';

const BAR_MAX = 104;
const barH = (v: number) => Math.max(Math.round(v * BAR_MAX), 2);

/**
 * Thu gom rơm (DDThuGom, FN-30 B5, G8-11): rơm thực tế so với dự kiến (số cuộn dự kiến × kg bình quân/cuộn), lô đạt /
 * không đạt, % cuộn mẫu đạt, theo Cán bộ HTX phụ trách, rơm nhập kho 8 tuần.
 */
export default function DDThuGom() {
  const home = useHome();
  const seasons = useReportSeasons();
  const [seasonId, setSeasonId] = useState<string | null>(null);
  const q = useStrawReport({ seasonId });
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const pct = pctOf(r.actualTon, r.expectedTon);
  const staffMax = maxOf(r.byStaff.flatMap((b) => [b.expectedTon, b.actualTon]));
  const weekMax = maxOf(r.weeks.map((w) => w.ton));
  const sub = vi.report.sub(home.data?.htxName ?? '', seasonLabel(r.season));
  return (
    <ReportScreen
      title={vi.report.straw.title}
      sub={sub}
      pdf={() => [
        {
          title: vi.report.straw.title,
          rows: [
            [vi.report.straw.hero(num(r.actualTon), num(r.expectedTon), pct)],
            [vi.report.straw.rolls(r.receivedRolls, r.expectedRolls)],
            [vi.report.straw.batches(r.batchesPassed, r.batchesFailed)],
            [vi.report.straw.samples(pctCount(r.samplesPassed, r.samples))],
          ],
        },
        {
          title: vi.report.byStaff,
          rows: r.byStaff.map((b) => [staffLabel(b.staff), num(b.expectedTon), num(b.actualTon)]),
        },
        {
          title: vi.report.straw.weeks,
          rows: r.weeks.map((w) => [weekLabel(w.weekStart), num(w.ton)]),
        },
      ]}
      tabs={
        <SeasonChips
          seasons={seasons.data?.items ?? []}
          value={r.season.seasonId}
          onChange={setSeasonId}
        />
      }
    >
      {r.kgPerRoll === undefined ? <Strip text={vi.report.straw.noKg} /> : null}
      <Panel>
        <Hero value={num(r.actualTon)} unit={vi.report.straw.heroUnit(num(r.expectedTon), pct)} />
        <View style={gs.badges}>
          <Badge text={vi.report.straw.passed(r.batchesPassed)} tone="ok" />
          {r.batchesFailed > 0 ? (
            <Badge text={vi.report.straw.failed(r.batchesFailed)} tone="danger" />
          ) : null}
          <Badge text={vi.report.straw.samples(pctCount(r.samplesPassed, r.samples))} />
        </View>
        <Note text={vi.report.straw.rolls(r.receivedRolls, r.expectedRolls)} />
      </Panel>
      <Panel title={vi.report.byStaff}>
        <Legend
          items={[
            { tone: color.border, text: vi.report.straw.expected },
            { tone: color.primary, text: vi.report.straw.actual },
          ]}
        />
        {r.byStaff.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {r.byStaff.length > 0 ? (
          <>
            <View style={gs.pairs}>
              {r.byStaff.map((b) => (
                <View key={b.staff.staffId ?? 'none'} style={gs.pair}>
                  <Text style={gs.pairPct}>{vi.report.pct(pctOf(b.actualTon, b.expectedTon))}</Text>
                  <View style={gs.pairBars}>
                    <View
                      style={[
                        gs.bar,
                        {
                          height: barH(share(b.expectedTon, staffMax)),
                          backgroundColor: color.border,
                        },
                      ]}
                    />
                    <View
                      style={[
                        gs.bar,
                        {
                          height: barH(share(b.actualTon, staffMax)),
                          backgroundColor: color.primary,
                        },
                      ]}
                    />
                  </View>
                </View>
              ))}
            </View>
            <View style={gs.names}>
              {r.byStaff.map((b) => (
                <Text key={b.staff.staffId ?? 'none'} style={gs.name} numberOfLines={2}>
                  {staffLabel(b.staff)}
                </Text>
              ))}
            </View>
          </>
        ) : null}
      </Panel>
      <Panel title={vi.report.straw.weeks}>
        <Columns
          items={r.weeks.map((w, i) => ({
            label: weekLabel(w.weekStart),
            value: share(w.ton, weekMax),
            text: num(w.ton),
            tone: i === r.weeks.length - 1 ? color.primary : color.primaryBorder,
          }))}
        />
      </Panel>
    </ReportScreen>
  );
}

const gs = StyleSheet.create({
  badges: { flexDirection: 'row', flexWrap: 'wrap', gap: 6 },
  pairs: {
    flexDirection: 'row',
    alignItems: 'flex-end',
    gap: 10,
    height: 134,
    borderBottomWidth: 1,
    borderBottomColor: color.border,
  },
  pair: { flex: 1, alignItems: 'center', justifyContent: 'flex-end', gap: 4 },
  pairPct: { fontSize: fontSize.chartLabel, color: color.text, fontFamily: fonts.bold },
  pairBars: { flexDirection: 'row', alignItems: 'flex-end', gap: 2 },
  bar: { width: 18, borderTopLeftRadius: 4, borderTopRightRadius: 4 },
  names: { flexDirection: 'row', gap: 10 },
  name: {
    flex: 1,
    textAlign: 'center',
    fontSize: fontSize.chartLabel,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
});
