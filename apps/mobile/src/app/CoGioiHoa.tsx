import { useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, space } from '@htx/ui-tokens';
import { BarRow, Kpi, KpiRow, Legend, Panel, SeasonChips, Track } from '@/components/charts';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, LoadError, Loading, fonts } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useMechReport, useReportSeasons } from '@/hooks/useReport';
import { num, seasonLabel } from '@/logic/report';
import type { NamedCount } from '@htx/api-client';

/**
 * Cơ giới hóa (CoGioiHoa, FN-30 B10, AC-03, G8-03; dựng theo khung BaoCaoMay): lượt dùng máy từ bước nhật ký và đợt
 * thu, nguồn máy (HTX, thuê ngoài, của Cán bộ HTX), khối lượng theo loại máy, theo cây trồng, theo khâu.
 */
export default function CoGioiHoa() {
  const home = useHome();
  const seasons = useReportSeasons();
  const [seasonId, setSeasonId] = useState<string | null>(null);
  const q = useMechReport({ seasonId });
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const maxUses = Math.max(1, ...r.byMachine.map((m) => m.uses));
  const counts = (items: readonly NamedCount[]) => {
    const max = Math.max(1, ...items.map((x) => x.count));
    return items.length === 0 ? (
      <Empty text={vi.report.empty} />
    ) : (
      items.map((x) => (
        <BarRow
          key={x.name}
          label={x.name}
          value={x.count / max}
          text={vi.report.mech.usesN(x.count)}
        />
      ))
    );
  };
  const workloads = (m: (typeof r.byMachine)[number]) =>
    m.workloads.map((w) => `${num(w.quantity)} ${vi.catalog.workUnit[w.unit]}`).join(' · ');
  return (
    <ReportScreen
      title={vi.report.mech.title}
      sub={vi.report.sub(home.data?.htxName ?? '', seasonLabel(r.season))}
      pdf={() => [
        {
          title: vi.report.mech.uses,
          rows: [[vi.report.mech.usesN(r.uses), vi.report.mech.split(r.own, r.rented, r.staff)]],
        },
        {
          title: vi.report.mech.byMachine,
          rows: r.byMachine.map((m) => [m.name, vi.report.mech.usesN(m.uses), workloads(m)]),
        },
        {
          title: vi.report.mech.byCrop,
          rows: r.byCrop.map((x) => [x.name, vi.report.mech.usesN(x.count)]),
        },
        {
          title: vi.report.mech.byStage,
          rows: r.byStage.map((x) => [x.name, vi.report.mech.usesN(x.count)]),
        },
      ]}
    >
      <SeasonChips
        seasons={seasons.data?.items ?? []}
        value={r.season.seasonId}
        onChange={setSeasonId}
      />
      <KpiRow>
        <Kpi label={vi.report.mech.uses} value={vi.report.mech.usesN(r.uses)} />
        <Kpi label={vi.report.mech.own} value={String(r.own)} />
        <Kpi label={vi.report.mech.rented} value={String(r.rented)} />
        <Kpi label={vi.report.mech.staff} value={String(r.staff)} />
      </KpiRow>
      <Panel title={vi.report.mech.byMachine}>
        <Legend
          items={[
            { tone: color.primary, text: vi.report.mech.own },
            { tone: color.warning, text: vi.report.mech.rented },
            { tone: color.secondary, text: vi.report.mech.staff },
          ]}
        />
        {r.byMachine.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {r.byMachine.map((m) => (
          <View key={m.machineTypeId} style={st.machine}>
            <View style={st.head}>
              <Text style={st.name}>{m.name}</Text>
              <Text style={st.uses}>{vi.report.mech.usesN(m.uses)}</Text>
            </View>
            <Track
              parts={[
                { value: m.own / maxUses, tone: color.primary },
                { value: m.rented / maxUses, tone: color.warning },
                { value: m.staff / maxUses, tone: color.secondary },
              ]}
            />
            <Text style={st.sub}>{workloads(m)}</Text>
          </View>
        ))}
      </Panel>
      <Panel title={vi.report.mech.byCrop}>{counts(r.byCrop)}</Panel>
      <Panel title={vi.report.mech.byStage}>{counts(r.byStage)}</Panel>
    </ReportScreen>
  );
}

const st = StyleSheet.create({
  machine: { gap: space[1] },
  head: { flexDirection: 'row', alignItems: 'baseline', gap: space[2] },
  name: { flex: 1, fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  uses: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.heavy },
  sub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
});
