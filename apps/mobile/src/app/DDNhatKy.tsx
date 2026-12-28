import { useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize } from '@htx/ui-tokens';
import {
  Hero,
  Legend,
  LineChart,
  Note,
  Panel,
  PanelRow,
  SeasonChips,
  TabButton,
  Track,
} from '@/components/charts';
import { Badge } from '@/components/production';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, LoadError, Loading, fonts } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useDiaryReport, useReportSeasons } from '@/hooks/useReport';
import { diarySummary, pctCount, seasonLabel, stack, staffLabel, weekLabel } from '@/logic/report';

const ALL = 'all';

/**
 * Ghi nhật ký sản xuất (DDNhatKy, FN-30 B3): % việc xong đúng hạn, đường 8 tuần, theo Cán bộ HTX phụ trách (thanh
 * Đúng hạn / Xong trễ / Chưa ghi), Cán bộ HTX có bước quá 7 ngày chưa ghi.
 */
export default function DDNhatKy() {
  const home = useHome();
  const seasons = useReportSeasons();
  const [seasonId, setSeasonId] = useState<string | null>(null);
  const [staffId, setStaffId] = useState<string>(ALL);
  const q = useDiaryReport({ seasonId, staffId: staffId === ALL ? null : staffId });
  // Danh sách Cán bộ HTX để lọc lấy từ báo cáo "Tất cả" (cùng khóa cache khi chưa lọc; người xem báo cáo có thể
  // không có quyền module Cán bộ HTX).
  const all = useDiaryReport({ seasonId });
  const options = (all.data?.byStaff ?? [])
    .filter((b) => b.staff.staffId)
    .map((b) => ({ value: b.staff.staffId ?? '', label: staffLabel(b.staff) }));
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const sum = diarySummary(r);
  const sub = `${vi.report.diary.sub(home.data?.htxName ?? '')} · ${seasonLabel(r.season)}`;
  return (
    <ReportScreen
      title={vi.report.diary.title}
      sub={sub}
      pdf={() => [
        {
          title: vi.report.diary.hero(sum.pct),
          rows: [[vi.report.diary.counts(r.due, r.onTime, r.late, r.missing)]],
        },
        {
          title: vi.report.byStaff,
          rows: r.byStaff.map((b) => [
            staffLabel(b.staff),
            `${b.onTime} ${vi.report.diary.onTime}`,
            `${b.late} ${vi.report.diary.late}`,
            `${b.missing} ${vi.report.diary.missing}`,
          ]),
        },
        {
          title: vi.report.diary.overdue,
          rows: r.overdue.map((o) => [staffLabel(o.staff), vi.report.diary.days(o.maxDays)]),
        },
      ]}
      tabs={
        <>
          <SeasonChips
            seasons={seasons.data?.items ?? []}
            value={r.season.seasonId}
            onChange={setSeasonId}
          />
          {options.length > 0
            ? [{ value: ALL, label: vi.report.allStaff }, ...options].map((o) => (
                <TabButton
                  key={o.value}
                  title={o.label}
                  on={o.value === staffId}
                  onPress={() => setStaffId(o.value)}
                />
              ))
            : null}
        </>
      }
    >
      <Panel>
        <Hero
          value={vi.report.pct(sum.pct)}
          unit={vi.report.diary.heroUnit}
          delta={
            sum.deltaPoints === null
              ? undefined
              : sum.deltaPoints >= 0
                ? vi.report.diary.up(sum.deltaPoints)
                : vi.report.diary.down(-sum.deltaPoints)
          }
          down={sum.deltaPoints !== null && sum.deltaPoints < 0}
        />
        <LineChart
          max={100_000n}
          series={[
            { values: sum.weekly.map((v) => (v === null ? null : String(v))), tone: color.primary },
          ]}
        />
        <View style={ds.axis}>
          {r.weeks.map((w) => (
            <Text key={w.weekStart} style={ds.axisText}>
              {weekLabel(w.weekStart)}
            </Text>
          ))}
        </View>
        <Note text={vi.report.diary.counts(r.due, r.onTime, r.late, r.missing)} />
      </Panel>
      <Panel title={vi.report.byStaff} sub={vi.report.diary.dueSub}>
        <Legend
          items={[
            { tone: color.primary, text: vi.report.diary.onTime },
            { tone: color.secondary, text: vi.report.diary.late },
            { tone: color.border, text: vi.report.diary.missing },
          ]}
        />
        {r.byStaff.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {r.byStaff.map((b) => {
          const [a, l, m] = stack(b.onTime, b.late, b.missing);
          return (
            <View key={b.staff.staffId ?? 'none'} style={ds.staff}>
              <View style={ds.staffHead}>
                <Text style={ds.staffName}>{staffLabel(b.staff)}</Text>
                <Text style={ds.staffPct}>
                  {vi.report.diary.staffPct(pctCount(b.onTime, b.onTime + b.late + b.missing))}
                </Text>
              </View>
              <Track
                parts={[
                  { value: a, tone: color.primary },
                  { value: l, tone: color.secondary },
                  { value: m, tone: color.border },
                ]}
              />
            </View>
          );
        })}
      </Panel>
      <Panel
        title={vi.report.diary.overdue}
        right={
          r.overdue.length > 0 ? (
            <Badge text={vi.report.sowing.people(r.overdue.length)} tone="danger" />
          ) : null
        }
      >
        {r.overdue.length === 0 ? <Empty text={vi.report.empty} /> : null}
        <View>
          {r.overdue.map((o, i) => (
            <PanelRow
              key={o.staff.staffId ?? 'none'}
              first={i === 0}
              title={staffLabel(o.staff)}
              sub={vi.report.diary.overdueRow(o.steps)}
              value={vi.report.diary.days(o.maxDays)}
            />
          ))}
        </View>
      </Panel>
    </ReportScreen>
  );
}

const ds = StyleSheet.create({
  axis: { flexDirection: 'row' },
  axisText: {
    flex: 1,
    textAlign: 'center',
    fontSize: fontSize.chartLabel,
    color: color.textMuted,
    fontFamily: fonts.bold,
  },
  staff: { gap: 4 },
  staffHead: { flexDirection: 'row', justifyContent: 'space-between', gap: 8 },
  staffName: { flex: 1, fontSize: fontSize.small, color: color.text, fontFamily: fonts.regular },
  staffPct: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
});
