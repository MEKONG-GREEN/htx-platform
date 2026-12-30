import { useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { getServiceMachineReportExportUrl } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Legend, Panel, StatGrid, StatTile, TabButton, Track } from '@/components/charts';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, ErrorBanner, LoadError, Loading, Strip, fonts } from '@/components/ui';
import { useMachineReport } from '@/hooks/useSales';
import { downloadAndOpen } from '@/lib/download';
import { money, unitPrice } from '@/logic/money';
import { percent } from '@/logic/sales';

/**
 * Báo cáo máy móc (BaoCaoMay, FN-20 B5): chọn năm; số lần làm dịch vụ, lần thuê máy ngoài, tiền thu được (phiếu chưa
 * hủy, BR-04, BR-05); dòng theo loại máy với thanh máy nội bộ / thuê ngoài, giá đ/ngày công (G6-06); Xuất Excel.
 */
export default function BaoCaoMay() {
  const [year, setYear] = useState<number | null>(null);
  const q = useMachineReport(year);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const exportExcel = async () => {
    setBusy(true);
    setMsg(null);
    try {
      const name = await downloadAndOpen(
        getServiceMachineReportExportUrl({ year: r.year }),
        `bao-cao-may-${r.year}.xlsx`,
      );
      setMsg({ ok: true, text: vi.machineReport.exported(name) });
    } catch {
      setMsg({ ok: false, text: vi.machineReport.exportFailed });
    } finally {
      setBusy(false);
    }
  };
  const max = Math.max(...r.items.map((x) => x.count), 1);
  return (
    <ReportScreen
      title={vi.machineReport.title}
      sub={vi.machineReport.year(r.year)}
      tabs={
        r.years.length > 1
          ? r.years.map((y) => (
              <TabButton
                key={y}
                title={vi.machineReport.year(y)}
                on={y === r.year}
                onPress={() => setYear(y)}
              />
            ))
          : undefined
      }
      footer={
        <Button title={vi.machineReport.export} onPress={() => void exportExcel()} loading={busy} />
      }
    >
      {msg ? msg.ok ? <Strip text={msg.text} /> : <ErrorBanner text={msg.text} /> : null}
      <StatGrid>
        <StatTile
          label={vi.machineReport.count}
          value={vi.machineReport.countValue(r.count)}
          sub={vi.machineReport.countSub}
        />
        <StatTile
          label={vi.machineReport.rented}
          value={vi.machineReport.rentedValue(r.rentedCount, r.count)}
          sub={vi.machineReport.rentedSub(percent(r.rentedCount, r.count))}
          tone={color.secondary}
        />
      </StatGrid>
      <View style={ms.amount}>
        <View style={ms.amountText}>
          <Text style={ms.amountLabel}>{vi.machineReport.amount}</Text>
          <Text style={ms.amountSub}>{vi.machineReport.amountSub}</Text>
        </View>
        <Text style={ms.amountValue}>{money(r.amount)}</Text>
      </View>
      <Panel title={vi.machineReport.items}>
        <Legend
          items={[
            { tone: color.primary, text: vi.machineReport.own },
            { tone: color.secondary, text: vi.machineReport.outside },
          ]}
        />
        {r.items.length === 0 ? <Empty text={vi.machineReport.empty} /> : null}
        {r.items.map((i, k) => (
          <View key={i.machineTypeId} style={[ms.sv, k > 0 && ms.svLine]}>
            <View style={ms.svHead}>
              <Text style={[ms.svName, i.count === 0 && ms.mutedText]}>{i.name}</Text>
              <Text style={ms.svCount}>
                {vi.machineReport.itemCount(i.count, i.ownCount, i.rentedCount)}
              </Text>
            </View>
            <Track
              parts={[
                { value: i.ownCount / max, tone: color.primary },
                { value: i.rentedCount / max, tone: color.secondary },
              ]}
            />
            <Text style={ms.svSub}>
              {vi.machineReport.itemPrice(
                i.avgUnitPrice ? unitPrice(i.avgUnitPrice, vi.machineReport.dayUnit) : null,
                money(i.amount),
              )}
            </Text>
          </View>
        ))}
      </Panel>
    </ReportScreen>
  );
}

const ms = StyleSheet.create({
  amount: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 12,
    paddingVertical: 12,
    paddingHorizontal: 14,
    borderRadius: 16,
    borderWidth: 1,
    borderColor: color.primarySoft,
    backgroundColor: color.surface,
  },
  amountText: { flex: 1 },
  amountLabel: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.bold },
  amountSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  amountValue: {
    flexShrink: 1,
    fontSize: 22,
    letterSpacing: -0.6,
    color: color.primary,
    fontFamily: fonts.heavy,
  },
  sv: { gap: 6, paddingVertical: 10 },
  svLine: { borderTopWidth: 1, borderTopColor: color.divider },
  svHead: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'baseline', gap: 8 },
  svName: { flex: 1, fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  mutedText: { color: color.textMuted },
  svCount: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  svSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
});
