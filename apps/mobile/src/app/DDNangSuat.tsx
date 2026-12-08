import { useState } from 'react';
import { Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { BarRow, LineChart, Panel, SeasonChips } from '@/components/charts';
import { Chips, s } from '@/components/production';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, LoadError, Loading } from '@/components/ui';
import { useVarieties } from '@/hooks/useProduction';
import { useHome } from '@/hooks/usePlatform';
import { useReportSeasons, useYieldReport } from '@/hooks/useReport';
import { maxOf, num, seasonLabel, share, staffLabel } from '@/logic/report';

const ALL = 'all';

/**
 * Năng suất & vật tư (DDNangSuat, FN-30 B4): năng suất theo Cán bộ HTX phụ trách, năng suất HTX qua 5 vụ, vật tư
 * (giống, phân) trên 1 ha. Không vẽ đường "Quy ước" vì không có nguồn số (BR-04, G8-02).
 */
export default function DDNangSuat() {
  const home = useHome();
  const seasons = useReportSeasons();
  const varieties = useVarieties();
  const [seasonId, setSeasonId] = useState<string | null>(null);
  const [varietyId, setVarietyId] = useState<string>(ALL);
  const q = useYieldReport({ seasonId, varietyId: varietyId === ALL ? null : varietyId });
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const unit = (u: (typeof r.items)[number]['unit']) => vi.catalog.yieldUnit[u].toLowerCase();
  const max = maxOf(r.items.map((i) => i.perHa));
  const histMax = maxOf(r.history.map((h) => h.perHa));
  const sub = vi.report.sub(home.data?.htxName ?? '', seasonLabel(r.season));
  return (
    <ReportScreen
      title={vi.report.yield.title}
      sub={sub}
      pdf={() => [
        {
          title: vi.report.byStaff,
          rows: [...r.items, ...r.totals].map((i) => [
            i.staff ? staffLabel(i.staff) : vi.report.yield.wholeHtx,
            `${num(i.perHa)} ${vi.report.yield.perHa(unit(i.unit))}`,
            vi.report.yield.row(num(i.quantity), unit(i.unit), num(i.areaHa)),
          ]),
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
      ]}
    >
      <SeasonChips
        seasons={seasons.data?.items ?? []}
        value={r.season.seasonId}
        onChange={setSeasonId}
      />
      <Chips<string>
        options={[
          { value: ALL, label: vi.report.allVariety },
          ...(varieties.data ?? []).map((v) => ({ value: v.id, label: v.name })),
        ]}
        value={varietyId}
        onChange={setVarietyId}
      />
      <Panel title={vi.report.byStaff}>
        {r.items.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {r.items.map((i) => (
          <BarRow
            key={`${i.staff?.staffId ?? 'none'}-${i.unit}`}
            label={i.staff ? staffLabel(i.staff) : vi.report.yield.wholeHtx}
            value={share(i.perHa, max)}
            text={`${num(i.perHa)} ${vi.report.yield.perHa(unit(i.unit))}`}
            sub={vi.report.yield.row(num(i.quantity), unit(i.unit), num(i.areaHa))}
          />
        ))}
        {r.totals.map((t) => (
          <View key={t.unit} style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.strong}>{vi.report.yield.wholeHtx}</Text>
            <Text style={s.strong}>{`${num(t.perHa)} ${vi.report.yield.perHa(unit(t.unit))}`}</Text>
          </View>
        ))}
      </Panel>
      <Panel title={vi.report.yield.history}>
        <LineChart
          max={histMax}
          series={[{ values: r.history.map((h) => h.perHa), tone: color.primary }]}
        />
        <View style={{ flexDirection: 'row' }}>
          {r.history.map((h) => (
            <Text
              key={h.seasonId}
              style={[s.muted, { flex: 1, textAlign: 'center', fontSize: 11 }]}
            >
              {`${seasonLabel(h).split(' ')[0] ?? ''} ${String(h.year).slice(2)}\n${num(h.perHa)}`}
            </Text>
          ))}
        </View>
      </Panel>
      <Panel title={vi.report.yield.materials}>
        {r.materials.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {r.materials.length > 0 ? (
          <View style={[s.row, { gap: space[2] }]}>
            <Text style={[s.muted, { flex: 2 }]}>{vi.report.yield.colStaff}</Text>
            <Text style={[s.muted, { flex: 1, textAlign: 'right' }]}>
              {vi.report.yield.colSeed}
            </Text>
            <Text style={[s.muted, { flex: 1, textAlign: 'right' }]}>
              {vi.report.yield.colFertilizer}
            </Text>
          </View>
        ) : null}
        {r.materials.map((m) => (
          <View key={m.staff.staffId ?? 'none'} style={[s.row, { gap: space[2] }]}>
            <Text style={[s.strong, { flex: 2 }]}>{staffLabel(m.staff)}</Text>
            <Text style={[s.strong, { flex: 1, textAlign: 'right' }]}>{num(m.seedKgPerHa)}</Text>
            <Text style={[s.strong, { flex: 1, textAlign: 'right' }]}>
              {num(m.fertilizerKgPerHa)}
            </Text>
          </View>
        ))}
      </Panel>
    </ReportScreen>
  );
}
