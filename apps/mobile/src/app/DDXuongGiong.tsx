import { useState } from 'react';
import { Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { BarRow, Kpi, KpiRow, Legend, LineChart, Panel, SeasonChips } from '@/components/charts';
import { s } from '@/components/production';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, ErrorBanner, LinkButton, LoadError, Loading, Strip } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useReportSeasons, useSowingRemind, useSowingReport } from '@/hooks/useReport';
import { dm } from '@/logic/production';
import { maxOf, num, pctOf, seasonLabel, share, sowingSummary, staffLabel } from '@/logic/report';

/**
 * Tiến độ xuống giống (DDXuongGiong, FN-30 B2, G8-01): diện tích đã xuống giống so với kế hoạch, đường cộng dồn Thực
 * tế và Kế hoạch HTX, theo Cán bộ HTX phụ trách (G8-12), "Gửi nhắc lại" cho người chưa xuống giống (G8-09).
 */
export default function DDXuongGiong() {
  const home = useHome();
  const seasons = useReportSeasons();
  const [seasonId, setSeasonId] = useState<string | null>(null);
  const q = useSowingReport({ seasonId });
  const remind = useSowingRemind();
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const sum = sowingSummary(r);
  const label = seasonLabel(r.season);
  const sub = vi.report.sub(home.data?.htxName ?? '', label);
  const staffMax = maxOf(r.byStaff.map((b) => b.planHa));
  const send = () =>
    remind.mutate(
      { seasonId: r.season.seasonId },
      {
        onSuccess: (res) =>
          setMsg({
            ok: true,
            text:
              res.status === 'queued'
                ? vi.form.queued
                : res.data.sent > 0
                  ? vi.report.sowing.reminded(res.data.sent)
                  : vi.report.sowing.remindNone,
          }),
        onError: () => setMsg({ ok: false, text: vi.report.exportFailed }),
      },
    );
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
    >
      {msg ? msg.ok ? <Strip text={msg.text} /> : <ErrorBanner text={msg.text} /> : null}
      <SeasonChips
        seasons={seasons.data?.items ?? []}
        value={r.season.seasonId}
        onChange={setSeasonId}
      />
      <Panel
        title={vi.report.sowing.panel}
        sub={vi.report.sowing.frame(dm(r.season.startsOn), dm(r.season.endsOn))}
      >
        <Text style={[s.checkLabel, { fontSize: 22 }]}>
          {vi.report.sowing.hero(num(r.sownHa), num(r.planHa), sum.pct)}
        </Text>
        <Text style={[s.muted, { color: color.success }]}>
          {vi.report.sowing.delta(num(sum.delta))}
        </Text>
        <LineChart
          max={sum.max}
          marker={sum.todayIndex}
          series={[
            { values: sum.plan, tone: color.textMuted, dashed: true },
            { values: sum.actual, tone: color.primary },
          ]}
        />
        <Legend
          items={[
            { tone: color.primary, text: vi.report.sowing.actual },
            { tone: color.textMuted, text: vi.report.sowing.plan, dashed: true },
            { tone: color.textDisabled, text: vi.report.sowing.today, dashed: true },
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
      <KpiRow>
        <Kpi
          label={vi.report.sowing.sownStaff}
          value={`${sum.sownStaff} / ${r.byStaff.filter((b) => b.staff.staffId).length}`}
        />
        <Kpi label={vi.report.sowing.notSown} value={vi.report.sowing.people(sum.notSown)} />
      </KpiRow>
      {sum.notSown > 0 ? (
        <View style={{ alignItems: 'flex-end', paddingHorizontal: space[2] }}>
          <LinkButton title={vi.report.sowing.remind} onPress={send} />
        </View>
      ) : null}
    </ReportScreen>
  );
}
