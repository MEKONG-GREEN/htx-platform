import { useState } from 'react';
import { Text, View } from 'react-native';
import { getServiceMachineReportExportUrl } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Chips, s } from '@/components/production';
import {
  AppBar,
  Card,
  Empty,
  ErrorBanner,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
  Strip,
} from '@/components/ui';
import { useMachineReport } from '@/hooks/useSales';
import { downloadAndOpen } from '@/lib/download';
import { money, qty } from '@/logic/inventory';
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
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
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
  const stat = (label: string, value: string, sub: string) => (
    <Card style={{ flexBasis: '47%', flexGrow: 1, gap: space[1] }}>
      <Text style={s.muted}>{label}</Text>
      <Text style={s.checkLabel}>{value}</Text>
      <Text style={s.muted}>{sub}</Text>
    </Card>
  );
  return (
    <Screen
      bar={<AppBar title={vi.machineReport.title} sub={vi.machineReport.year(r.year)} />}
      footer={
        <Button title={vi.machineReport.export} onPress={() => void exportExcel()} loading={busy} />
      }
    >
      {msg ? msg.ok ? <Strip text={msg.text} /> : <ErrorBanner text={msg.text} /> : null}
      {r.years.length > 1 ? (
        <Chips<string>
          options={r.years.map((y) => ({ value: String(y), label: vi.machineReport.year(y) }))}
          value={String(r.year)}
          onChange={(v) => setYear(Number(v))}
        />
      ) : null}
      <View style={[s.row, { flexWrap: 'wrap', gap: space[2] }]}>
        {stat(
          vi.machineReport.count,
          vi.machineReport.countValue(r.count),
          vi.machineReport.countSub,
        )}
        {stat(
          vi.machineReport.rented,
          vi.machineReport.rentedValue(r.rentedCount, r.count),
          vi.machineReport.rentedSub(percent(r.rentedCount, r.count)),
        )}
        {stat(vi.machineReport.amount, money(r.amount), vi.machineReport.amountSub)}
      </View>
      <SectionLabel text={vi.machineReport.items} />
      <View style={[s.row, { gap: space[3] }]}>
        <Legend tone={color.primary} text={vi.machineReport.own} />
        <Legend tone={color.warning} text={vi.machineReport.outside} />
      </View>
      {r.items.length === 0 ? <Empty text={vi.machineReport.empty} /> : null}
      {r.items.map((i) => {
        const max = Math.max(...r.items.map((x) => x.count), 1);
        return (
          <Card key={i.machineTypeId} style={{ gap: space[1] }}>
            <View style={[s.row, { justifyContent: 'space-between' }]}>
              <Text style={s.checkLabel}>{i.name}</Text>
              <Text style={s.muted}>
                {vi.machineReport.itemCount(i.count, i.ownCount, i.rentedCount)}
              </Text>
            </View>
            <View
              style={{
                flexDirection: 'row',
                height: 8,
                borderRadius: 4,
                overflow: 'hidden',
                backgroundColor: color.neutralSoft,
              }}
            >
              <View style={{ flex: i.ownCount, backgroundColor: color.primary }} />
              <View style={{ flex: i.rentedCount, backgroundColor: color.warning }} />
              <View style={{ flex: max - i.count }} />
            </View>
            <Text style={s.muted}>
              {vi.machineReport.itemPrice(
                i.avgUnitPrice ? qty(i.avgUnitPrice) : null,
                money(i.amount),
              )}
            </Text>
          </Card>
        );
      })}
    </Screen>
  );
}

function Legend({ tone, text }: { tone: string; text: string }) {
  return (
    <View style={[s.row, { gap: space[1] }]}>
      <View style={{ width: 10, height: 10, borderRadius: 5, backgroundColor: tone }} />
      <Text style={s.muted}>{text}</Text>
    </View>
  );
}
