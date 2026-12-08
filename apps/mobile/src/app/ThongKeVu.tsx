import { useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { BarRow, Kpi, KpiRow, Panel, SeasonChips } from '@/components/charts';
import { s } from '@/components/production';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, LoadError, Loading } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useReportSeasons, useStatsReport } from '@/hooks/useReport';
import { maxOf, num, pctOf, seasonLabel, share, staffLabel } from '@/logic/report';
import type { UnitQuantity } from '@htx/api-client';

const harvestText = (h: readonly UnitQuantity[]) =>
  h.length === 0
    ? '0'
    : h.map((x) => `${num(x.quantity)} ${vi.catalog.yieldUnit[x.unit].toLowerCase()}`).join(' · ');

/**
 * Thống kê vụ (ThongKeVu, FN-30 B8; mở từ menu Báo cáo hoặc HoSoHTX, có thể kèm seasonId): giống, phân, lúa, rơm của
 * vụ; giống theo loại; bảng theo Cán bộ HTX (G8-12 đổi chữ "Hộ").
 */
export default function ThongKeVu() {
  const params = useLocalSearchParams<{ seasonId?: string }>();
  const home = useHome();
  const seasons = useReportSeasons();
  const [seasonId, setSeasonId] = useState<string | null>(params.seasonId ?? null);
  const q = useStatsReport({ seasonId });
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const seedMax = maxOf(r.seeds.map((x) => x.quantity));
  return (
    <ReportScreen
      title={vi.report.stats.title}
      sub={vi.report.sub(home.data?.htxName ?? '', seasonLabel(r.season))}
      pdf={() => [
        {
          title: vi.report.stats.title,
          rows: [
            [vi.report.stats.seed, vi.report.kg(num(r.seedKg))],
            [vi.report.stats.fertilizer, vi.report.kg(num(r.fertilizerKg))],
            [vi.report.stats.harvest, harvestText(r.harvest)],
            [vi.report.stats.straw, vi.report.ton(num(r.strawTon))],
          ],
        },
        {
          title: vi.report.stats.seeds,
          rows: r.seeds.map((x) => [x.name, `${num(x.quantity)} ${x.unit}`]),
        },
        {
          title: vi.report.stats.byStaff,
          rows: [
            [
              vi.report.yield.colStaff,
              vi.report.stats.colSeed,
              vi.report.stats.colFertilizer,
              vi.report.stats.colHarvest,
              vi.report.stats.colStraw,
            ],
            ...r.byStaff.map((b) => [
              staffLabel(b.staff),
              num(b.seedKg),
              num(b.fertilizerKg),
              harvestText(b.harvest),
              num(b.strawTon),
            ]),
          ],
        },
      ]}
    >
      <SeasonChips
        seasons={seasons.data?.items ?? []}
        value={r.season.seasonId}
        onChange={setSeasonId}
      />
      <KpiRow>
        <Kpi
          label={vi.report.stats.seed}
          value={vi.report.kg(num(r.seedKg))}
          sub={vi.report.stats.kinds(r.seedKinds)}
        />
        <Kpi
          label={vi.report.stats.fertilizer}
          value={vi.report.kg(num(r.fertilizerKg))}
          sub={vi.report.stats.kinds(r.fertilizerKinds)}
        />
        <Kpi
          label={vi.report.stats.harvest}
          value={harvestText(r.harvest)}
          sub={vi.report.stats.harvested(num(r.harvestedHa), num(r.planHa))}
        />
        <Kpi
          label={vi.report.stats.straw}
          value={vi.report.ton(num(r.strawTon))}
          sub={vi.report.stats.strawPct(pctOf(r.strawTon, r.strawExpectedTon))}
        />
      </KpiRow>
      <Panel title={vi.report.stats.seeds}>
        {r.seeds.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {r.seeds.map((x) => (
          <BarRow
            key={x.name}
            label={x.name}
            value={share(x.quantity, seedMax)}
            text={`${num(x.quantity)} ${x.unit}`}
          />
        ))}
      </Panel>
      <Panel title={vi.report.stats.byStaff}>
        {r.byStaff.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {r.byStaff.map((b) => (
          <View key={b.staff.staffId ?? 'none'} style={{ gap: space[1] }}>
            <Text style={s.strong}>{staffLabel(b.staff)}</Text>
            <Text style={s.muted}>
              {`${vi.report.stats.colSeed}: ${num(b.seedKg)} · ${vi.report.stats.colFertilizer}: ${num(b.fertilizerKg)}`}
            </Text>
            <Text style={s.muted}>
              {`${vi.report.stats.colHarvest}: ${b.harvested ? harvestText(b.harvest) : vi.report.stats.notHarvested} · ${vi.report.stats.colStraw}: ${num(b.strawTon)}`}
            </Text>
          </View>
        ))}
      </Panel>
    </ReportScreen>
  );
}
