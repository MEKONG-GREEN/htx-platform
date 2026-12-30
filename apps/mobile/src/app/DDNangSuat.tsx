import { useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize } from '@htx/ui-tokens';
import {
  BarRow,
  LineChart,
  Panel,
  PanelRow,
  SeasonChips,
  TabButton,
  TableRow,
} from '@/components/charts';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, LoadError, Loading, Strip, fonts } from '@/components/ui';
import { useLivestockBreeds, useVarieties } from '@/hooks/useProduction';
import { useHome } from '@/hooks/usePlatform';
import { useReportSeasons, useYieldReport } from '@/hooks/useReport';
import {
  breedFilterOptions,
  maxOf,
  num,
  seasonLabel,
  share,
  staffLabel,
  unconvertedText,
  yieldLine,
} from '@/logic/report';

const ALL = 'all';

/**
 * Năng suất & vật tư (DDNangSuat, FN-30 B4): năng suất theo Cán bộ HTX phụ trách, năng suất HTX qua 5 vụ, vật tư
 * (giống, phân) trên 1 ha. Không vẽ đường "Quy ước" vì không có nguồn số (BR-04, G8-02). Vật nuôi tính khối lượng mỗi
 * con xuất chuồng; lọc được theo giống vật nuôi; qua các vụ và vật tư trên 1 ha chỉ tính cây trồng.
 */
export default function DDNangSuat() {
  const home = useHome();
  const seasons = useReportSeasons();
  const varieties = useVarieties();
  const breeds = useLivestockBreeds();
  const [seasonId, setSeasonId] = useState<string | null>(null);
  const [varietyId, setVarietyId] = useState<string>(ALL);
  const q = useYieldReport({ seasonId, varietyId: varietyId === ALL ? null : varietyId });
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const unit = (u: (typeof r.items)[number]['unit']) => vi.catalog.yieldUnit[u].toLowerCase();
  const lines = r.items.map((i) => ({
    key: `${i.staff?.staffId ?? 'none'}-${i.kind}-${i.name ?? ''}-${i.unit}`,
    kind: i.kind,
    ...yieldLine(i, i.staff ? staffLabel(i.staff) : vi.report.yield.wholeHtx),
  }));
  const totals = r.totals.map((t) => yieldLine(t, vi.report.yield.wholeHtx));
  // Thanh chỉ so các dòng cùng loại (tấn/ha khác tấn/con).
  const maxCrop = maxOf(lines.filter((l) => l.kind === 'crop').map((l) => l.per));
  const maxHerd = maxOf(lines.filter((l) => l.kind === 'livestock').map((l) => l.per));
  const unconverted = unconvertedText(r.unconverted);
  const histMax = maxOf(r.history.map((h) => h.perHa));
  const sub = vi.report.sub(home.data?.htxName ?? '', seasonLabel(r.season));
  return (
    <ReportScreen
      title={vi.report.yield.title}
      sub={sub}
      pdf={() => [
        {
          title: vi.report.byStaff,
          rows: [...lines, ...totals].map((l) => [l.label, l.text, l.sub]),
        },
        {
          title: vi.report.yield.history,
          rows: r.history.map((h) => [
            seasonLabel(h),
            `${num(h.perHa)} ${vi.report.yield.perHa(unit(h.unit))}`,
          ]),
        },
        {
          title: vi.report.yield.materials,
          rows: [
            [vi.report.yield.colStaff, vi.report.yield.colSeed, vi.report.yield.colFertilizer],
            ...r.materials.map((m) => [
              staffLabel(m.staff),
              num(m.seedKgPerHa),
              num(m.fertilizerKgPerHa),
            ]),
          ],
        },
        ...(unconverted ? [{ title: vi.report.unconvertedTitle, rows: [[unconverted]] }] : []),
      ]}
      tabs={
        <>
          <SeasonChips
            seasons={seasons.data?.items ?? []}
            value={r.season.seasonId}
            onChange={setSeasonId}
          />
          {[
            { value: ALL, label: vi.report.allVariety },
            ...breedFilterOptions(varieties.data ?? [], breeds.data ?? []),
          ].map((o) => (
            <TabButton
              key={o.value}
              title={o.label}
              on={o.value === varietyId}
              onPress={() => setVarietyId(o.value)}
            />
          ))}
        </>
      }
    >
      <Panel title={vi.report.byStaff}>
        {r.items.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {lines.map((l) => (
          <BarRow
            key={l.key}
            label={l.label}
            value={share(l.per, l.kind === 'livestock' ? maxHerd : maxCrop)}
            text={l.text}
            sub={l.sub}
          />
        ))}
        {totals.length > 0 ? (
          <View>
            {totals.map((t) => (
              <PanelRow key={`${t.label}-${t.sub}`} title={t.label} value={t.text} />
            ))}
          </View>
        ) : null}
      </Panel>
      <Panel title={vi.report.yield.history} sub={vi.report.yield.cropOnly}>
        <LineChart
          max={histMax}
          series={[{ values: r.history.map((h) => h.perHa), tone: color.primary }]}
        />
        <View style={ns.axis}>
          {r.history.map((h) => (
            <Text key={h.seasonId} style={ns.axisText}>
              {`${seasonLabel(h).split(' ')[0] ?? ''} ${String(h.year).slice(2)}\n${num(h.perHa)}`}
            </Text>
          ))}
        </View>
      </Panel>
      <Panel title={vi.report.yield.materials} sub={vi.report.yield.cropOnly}>
        {unconverted ? <Strip text={unconverted} /> : null}
        {r.materials.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {r.materials.length > 0 ? (
          <View>
            <TableRow
              head
              first
              cells={[
                vi.report.yield.colStaff,
                vi.report.yield.colSeed,
                vi.report.yield.colFertilizer,
              ]}
            />
            {r.materials.map((m) => (
              <TableRow
                key={m.staff.staffId ?? 'none'}
                cells={[staffLabel(m.staff), num(m.seedKgPerHa), num(m.fertilizerKgPerHa)]}
              />
            ))}
          </View>
        ) : null}
      </Panel>
    </ReportScreen>
  );
}

const ns = StyleSheet.create({
  axis: { flexDirection: 'row' },
  axisText: {
    flex: 1,
    textAlign: 'center',
    fontSize: fontSize.chartLabel,
    color: color.textMuted,
    fontFamily: fonts.bold,
  },
});
