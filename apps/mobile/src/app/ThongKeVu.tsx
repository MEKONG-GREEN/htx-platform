import { useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { vi } from '@htx/shared';
import { color } from '@htx/ui-tokens';
import {
  BarRow,
  Panel,
  PanelRow,
  SeasonChips,
  StatGrid,
  StatTile,
  TableRow,
} from '@/components/charts';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, LoadError, Loading, Strip } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useReportSeasons, useStatsReport } from '@/hooks/useReport';
import {
  livestockText,
  livestockValue,
  maxOf,
  num,
  pctOf,
  seasonLabel,
  share,
  staffLabel,
  unconvertedText,
} from '@/logic/report';
import type { SeasonStatsStaff, UnitQuantity } from '@htx/api-client';

const COL = 56;

const harvestText = (h: readonly UnitQuantity[]) =>
  h.length === 0
    ? '0'
    : h.map((x) => `${num(x.quantity)} ${vi.catalog.yieldUnit[x.unit].toLowerCase()}`).join(' · ');

/** Ô sản lượng của thành viên: lúa (cây trồng), kèm xuất chuồng nếu có kế hoạch vật nuôi. */
const staffHarvest = (b: Pick<SeasonStatsStaff, 'harvest' | 'livestock'>) =>
  b.livestock.length === 0
    ? harvestText(b.harvest)
    : [b.harvest.length > 0 ? harvestText(b.harvest) : null, livestockText(b.livestock)]
        .filter(Boolean)
        .join(' · ');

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
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const unconverted = unconvertedText(r.unconverted);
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
            ...(r.livestock.length > 0
              ? [[vi.report.stats.livestock, livestockText(r.livestock)]]
              : []),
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
              staffHarvest(b),
              num(b.strawTon),
            ]),
          ],
        },
        ...(unconverted ? [{ title: vi.report.unconvertedTitle, rows: [[unconverted]] }] : []),
      ]}
      tabs={
        <SeasonChips
          seasons={seasons.data?.items ?? []}
          value={r.season.seasonId}
          onChange={setSeasonId}
        />
      }
    >
      <StatGrid>
        <StatTile
          label={vi.report.stats.seed}
          value={vi.report.kg(num(r.seedKg))}
          sub={vi.report.stats.kinds(r.seedKinds)}
        />
        <StatTile
          label={vi.report.stats.fertilizer}
          value={vi.report.kg(num(r.fertilizerKg))}
          sub={vi.report.stats.kinds(r.fertilizerKinds)}
        />
        <StatTile
          label={vi.report.stats.harvest}
          value={harvestText(r.harvest)}
          sub={vi.report.stats.harvested(num(r.harvestedHa), num(r.planHa))}
        />
        <StatTile
          label={vi.report.stats.straw}
          value={vi.report.ton(num(r.strawTon))}
          sub={vi.report.stats.strawPct(pctOf(r.strawTon, r.strawExpectedTon))}
        />
      </StatGrid>
      {unconverted ? <Strip text={unconverted} /> : null}
      {r.livestock.length > 0 ? (
        <Panel title={vi.report.stats.livestock}>
          {r.livestock.map((x) => (
            <PanelRow key={`${x.name}-${x.unit}`} title={x.name} value={livestockValue(x)} />
          ))}
        </Panel>
      ) : null}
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
        {r.byStaff.length > 0 ? (
          <View>
            <TableRow
              head
              first
              colWidth={COL}
              cells={[
                vi.report.yield.colStaff,
                vi.report.stats.colSeed,
                vi.report.stats.colFertilizer,
                vi.report.stats.colHarvest,
                vi.report.stats.colStraw,
              ]}
            />
            {r.byStaff.map((b) => (
              <TableRow
                key={b.staff.staffId ?? 'none'}
                colWidth={COL}
                cells={[
                  staffLabel(b.staff),
                  num(b.seedKg),
                  num(b.fertilizerKg),
                  b.harvested ? staffHarvest(b) : vi.report.stats.notHarvested,
                  num(b.strawTon),
                ]}
                tones={[undefined, undefined, undefined, b.harvested ? undefined : color.textMuted]}
              />
            ))}
            <TableRow
              strong
              colWidth={COL}
              cells={[
                vi.report.stats.total,
                num(r.seedKg),
                num(r.fertilizerKg),
                harvestText(r.harvest),
                num(r.strawTon),
              ]}
            />
          </View>
        ) : null}
      </Panel>
    </ReportScreen>
  );
}
