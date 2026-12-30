import { useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, radius } from '@htx/ui-tokens';
import { BarRow, Hero, Legend, LineChart, Panel, SeasonChips } from '@/components/charts';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, LoadError, Loading, cardShadow, fonts } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useReportSeasons, useSowingReport } from '@/hooks/useReport';
import { dm } from '@/logic/production';
import { maxOf, num, pctOf, seasonLabel, share, sowingSummary, staffLabel } from '@/logic/report';

/**
 * Tiến độ xuống giống (DDXuongGiong, FN-30 B2, G8-01): diện tích đã xuống giống so với kế hoạch, đường cộng dồn Thực
 * tế và Kế hoạch HTX, theo Thành viên HTX phụ trách (G8-12). "Gửi nhắc lại" (G8-09) bỏ 09/12: thành viên không dùng app.
 */
export default function DDXuongGiong() {
  const home = useHome();
  const seasons = useReportSeasons();
  const [seasonId, setSeasonId] = useState<string | null>(null);
  const q = useSowingReport({ seasonId });
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const sum = sowingSummary(r);
  const label = seasonLabel(r.season);
  const sub = vi.report.sub(home.data?.htxName ?? '', label);
  const staffMax = maxOf(r.byStaff.map((b) => b.planHa));
  return (
    <ReportScreen
      title={vi.report.sowing.title}
      sub={sub}
      pdf={() => [
        {
          title: vi.report.sowing.panel,
          rows: [[vi.report.sowing.hero(num(r.sownHa), num(r.planHa), sum.pct)]],
        },
        {
          title: vi.report.byStaff,
          rows: r.byStaff.map((b) => [
            staffLabel(b.staff),
            `${num(b.sownHa)} / ${num(b.planHa)} ha`,
          ]),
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
      <Panel
        title={vi.report.sowing.panel}
        sub={vi.report.sowing.frame(dm(r.season.startsOn), dm(r.season.endsOn))}
      >
        <Hero
          value={num(r.sownHa)}
          unit={vi.report.sowing.heroUnit(num(r.planHa), sum.pct)}
          delta={vi.report.sowing.delta(num(sum.delta))}
        />
        <Legend
          items={[
            { tone: color.primary, text: vi.report.sowing.actual },
            { tone: color.textDisabled, text: vi.report.sowing.plan, dashed: true },
            { tone: color.textMuted, text: vi.report.sowing.today, dashed: true },
          ]}
        />
        <LineChart
          max={sum.max}
          marker={sum.todayIndex}
          series={[
            { values: sum.plan, tone: color.textDisabled, dashed: true },
            { values: sum.actual, tone: color.primary },
          ]}
        />
      </Panel>
      <Panel title={vi.report.byStaff}>
        {r.byStaff.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {r.byStaff.map((b) => (
          <BarRow
            key={b.staff.staffId ?? 'none'}
            label={staffLabel(b.staff)}
            value={share(b.sownHa, staffMax)}
            text={vi.report.sowing.staffPct(pctOf(b.sownHa, b.planHa))}
            sub={`${num(b.sownHa)} / ${num(b.planHa)} ha`}
          />
        ))}
      </Panel>
      <View style={xs.split}>
        <View style={[xs.half, xs.halfLine]}>
          <Text style={xs.note}>{vi.report.sowing.sownStaff}</Text>
          <Text style={xs.big}>
            {`${sum.sownStaff} / ${r.byStaff.filter((b) => b.staff.staffId).length}`}
          </Text>
        </View>
        <View style={xs.half}>
          <Text style={xs.note}>{vi.report.sowing.notSown}</Text>
          <Text style={[xs.big, sum.notSown > 0 && { color: color.danger }]}>
            {vi.report.sowing.people(sum.notSown)}
          </Text>
        </View>
      </View>
    </ReportScreen>
  );
}

const xs = StyleSheet.create({
  split: {
    flexDirection: 'row',
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    ...cardShadow,
  },
  half: { flex: 1, paddingVertical: 12, paddingHorizontal: 14, gap: 2 },
  halfLine: { borderRightWidth: 1, borderRightColor: color.divider },
  note: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  big: { fontSize: 22, lineHeight: 28, color: color.text, fontFamily: fonts.heavy },
});
