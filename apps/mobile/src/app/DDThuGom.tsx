import { useState } from 'react';
import { Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { Columns, Kpi, KpiRow, Legend, Panel, SeasonChips, Track } from '@/components/charts';
import { s } from '@/components/production';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, LoadError, Loading, Strip } from '@/components/ui';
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
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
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
    >
      <SeasonChips
        seasons={seasons.data?.items ?? []}
        value={r.season.seasonId}
        onChange={setSeasonId}
      />
      {r.kgPerRoll === undefined ? <Strip text={vi.report.straw.noKg} /> : null}
      <Panel title={vi.report.straw.hero(num(r.actualTon), num(r.expectedTon), pct)}>
        <Track parts={[{ value: Math.min(pct, 100) / 100, tone: color.primary }]} />
        <Text style={s.muted}>{vi.report.straw.rolls(r.receivedRolls, r.expectedRolls)}</Text>
      </Panel>
      <KpiRow>
        <Kpi
          label={vi.report.straw.batches(r.batchesPassed, r.batchesFailed)}
          value={`${r.batchesPassed + r.batchesFailed}`}
        />
        <Kpi
          label={vi.report.straw.samples(pctCount(r.samplesPassed, r.samples))}
          value={`${r.samplesPassed} / ${r.samples}`}
        />
      </KpiRow>
      <Panel title={vi.report.byStaff}>
        <Legend
          items={[
            { tone: color.primaryBorder, text: vi.report.straw.expected },
            { tone: color.primary, text: vi.report.straw.actual },
          ]}
        />
        {r.byStaff.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {r.byStaff.map((b) => (
          <View key={b.staff.staffId ?? 'none'} style={{ gap: space[1] }}>
            <View style={[s.row, { justifyContent: 'space-between' }]}>
              <Text style={[s.strong, { flex: 1 }]}>{staffLabel(b.staff)}</Text>
              <Text style={s.muted}>{`${num(b.actualTon)} / ${num(b.expectedTon)} t`}</Text>
            </View>
            <Track parts={[{ value: share(b.expectedTon, staffMax), tone: color.primaryBorder }]} />
            <Track parts={[{ value: share(b.actualTon, staffMax), tone: color.primary }]} />
          </View>
        ))}
      </Panel>
      <Panel title={vi.report.straw.weeks}>
        <Columns
          items={r.weeks.map((w) => ({
            label: weekLabel(w.weekStart),
            value: share(w.ton, weekMax),
          }))}
        />
      </Panel>
    </ReportScreen>
  );
}
