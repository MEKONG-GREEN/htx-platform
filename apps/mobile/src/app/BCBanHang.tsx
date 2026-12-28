import { router } from 'expo-router';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { getReportExportUrl } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { BarRow, Columns, Kpi, KpiRow, Panel, PanelRow, TabButton } from '@/components/charts';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, ErrorBanner, GhostButton, LoadError, Loading, Strip } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useSalesReport } from '@/hooks/useReport';
import { downloadAndOpen } from '@/lib/download';
import { money } from '@/logic/inventory';
import { compactMoney } from '@/logic/money';
import { maxOf, seasonLabel, share } from '@/logic/report';

type Mode = 'year' | 'season';

/**
 * Bán hàng, doanh thu (BCBanHang, FN-30 B6): theo năm hoặc theo vụ; Doanh thu = tổng thành tiền hợp đồng chưa hủy
 * (AC-01), Đã thu theo "Ghi đã thu", Khách còn nợ = doanh thu − đã thu (G8-15); theo sản phẩm, theo tháng, khách hàng.
 */
export default function BCBanHang() {
  const home = useHome();
  const [mode, setMode] = useState<Mode>('year');
  const [year, setYear] = useState<number | null>(null);
  const [seasonId, setSeasonId] = useState<string | null>(null);
  const q = useSalesReport({
    year: mode === 'year' ? year : null,
    seasonId: mode === 'season' ? seasonId : null,
  });
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const label = r.season ? seasonLabel(r.season) : vi.report.sales.yearLabel(r.year ?? 0);
  const productMax = maxOf(r.byProduct.map((p) => `${p.amount}`));
  const monthMax = maxOf(r.byMonth.map((m) => `${m.amount}`));
  const exportExcel = async () => {
    setBusy(true);
    setMsg(null);
    try {
      const name = await downloadAndOpen(
        getReportExportUrl(r.season ? { seasonId: r.season.seasonId } : undefined),
        'bao-cao-htx.xlsx',
      );
      setMsg({ ok: true, text: vi.report.exported(name) });
    } catch {
      setMsg({ ok: false, text: vi.report.exportFailed });
    } finally {
      setBusy(false);
    }
  };
  return (
    <ReportScreen
      title={vi.report.sales.title}
      sub={vi.report.sub(home.data?.htxName ?? '', label)}
      pdf={() => [
        {
          title: label,
          rows: [
            [vi.report.sales.revenue, money(r.revenue)],
            [vi.report.sales.collected, money(r.collected)],
            [vi.report.sales.debt, money(r.debt)],
          ],
        },
        {
          title: vi.report.sales.byProduct,
          rows: r.byProduct.map((p) => [p.name, money(p.amount)]),
        },
        {
          title: vi.report.sales.byMonth,
          rows: r.byMonth.map((m) => [vi.report.sales.month(m.month), money(m.amount)]),
        },
        {
          title: vi.report.sales.customers,
          rows: r.customers.map((c) => [
            c.name,
            vi.report.sales.customerRow(c.contracts),
            money(c.amount),
            money(c.debt),
          ]),
        },
      ]}
      tabs={
        <>
          {(r.years.length > 0 ? r.years : r.year ? [r.year] : []).map((y) => (
            <TabButton
              key={`y-${y}`}
              title={vi.report.sales.yearLabel(y)}
              on={mode === 'year' && r.year === y}
              onPress={() => {
                setMode('year');
                setYear(y);
              }}
            />
          ))}
          {r.seasons.map((w) => (
            <TabButton
              key={w.seasonId}
              title={seasonLabel(w)}
              on={mode === 'season' && r.season?.seasonId === w.seasonId}
              onPress={() => {
                setMode('season');
                setSeasonId(w.seasonId);
              }}
            />
          ))}
        </>
      }
      footer={
        <View style={bs.foot}>
          <View style={bs.half}>
            <GhostButton
              title={vi.report.sales.exportExcel}
              onPress={() => {
                if (!busy) void exportExcel();
              }}
            />
          </View>
          <View style={bs.half}>
            <Button title={vi.report.sales.contracts} onPress={() => router.push('/DSSanPham')} />
          </View>
        </View>
      }
    >
      {msg ? msg.ok ? <Strip text={msg.text} /> : <ErrorBanner text={msg.text} /> : null}
      <KpiRow>
        <Kpi label={vi.report.sales.revenue} value={compactMoney(r.revenue)} />
        <Kpi
          label={vi.report.sales.collected}
          value={compactMoney(r.collected)}
          tone={color.primary}
        />
        <Kpi
          label={vi.report.sales.debt}
          value={compactMoney(r.debt)}
          tone={BigInt(r.debt) > 0n ? color.danger : undefined}
        />
      </KpiRow>
      <Panel title={vi.report.sales.byProduct}>
        {r.byProduct.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {r.byProduct.map((p) => (
          <BarRow
            key={p.name}
            label={p.name}
            value={share(`${p.amount}`, productMax)}
            text={compactMoney(p.amount)}
          />
        ))}
      </Panel>
      <Panel title={vi.report.sales.byMonth}>
        <Columns
          items={r.byMonth.map((m) => ({
            label: vi.report.sales.month(m.month),
            value: share(`${m.amount}`, monthMax),
            text: compactMoney(m.amount),
          }))}
        />
      </Panel>
      <Panel title={vi.report.sales.customers}>
        {r.customers.length === 0 ? <Empty text={vi.report.empty} /> : null}
        <View>
          {r.customers.map((c, i) => (
            <PanelRow
              key={c.name}
              first={i === 0}
              title={c.name}
              sub={`${vi.report.sales.customerRow(c.contracts)} · ${
                BigInt(c.debt) > 0n
                  ? vi.report.sales.owes(compactMoney(c.debt))
                  : vi.report.sales.paidFull
              }`}
              subTone={BigInt(c.debt) > 0n ? color.danger : undefined}
              value={compactMoney(c.amount)}
            />
          ))}
        </View>
      </Panel>
    </ReportScreen>
  );
}

const bs = StyleSheet.create({
  foot: { flexDirection: 'row', gap: space[3] },
  half: { flex: 1 },
});
