import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import { getReportExportUrl } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Badge, Chips, s } from '@/components/production';
import { TextField } from '@/components/TextField';
import { AppBar, Empty, ErrorBanner, Screen, Strip } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import {
  useDiaryReport,
  useLedgerReport,
  useReportSeasons,
  useSalesReport,
  useSowingReport,
} from '@/hooks/useReport';
import { downloadAndOpen } from '@/lib/download';
import {
  compactMoney,
  menuRows,
  pctOf,
  seasonLabel,
  type ReportKey,
  type ReportTab,
} from '@/logic/report';

/**
 * Menu Báo cáo (BaoCaoMenu, FN-30 B1): tìm báo cáo, tab Sản xuất / Kinh doanh / Kho, mỗi dòng có tên, mô tả, số tóm
 * tắt; thêm 3 dòng Thu gom rơm, Thống kê vụ, Cơ giới hóa (G8-03); "Xuất tất cả ra Excel" (mỗi báo cáo một sheet).
 */
export default function BaoCaoMenu() {
  const home = useHome();
  const seasons = useReportSeasons();
  const [tab, setTab] = useState<ReportTab>('production');
  const [query, setQuery] = useState('');
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const sowing = useSowingReport({ seasonId: null });
  const diary = useDiaryReport({ seasonId: null });
  const sales = useSalesReport({ year: null, seasonId: null });
  const ledger = useLedgerReport({ seasonId: null });
  const current = seasons.data?.items.find((w) => w.seasonId === seasons.data?.currentId);
  const badge = (
    k: ReportKey,
  ): { text: string; tone: 'ok' | 'info' | 'warn' | 'neutral' } | null => {
    switch (k) {
      case 'sowing':
        return sowing.data
          ? { text: vi.report.pct(pctOf(sowing.data.sownHa, sowing.data.planHa)), tone: 'ok' }
          : null;
      case 'diary':
        return diary.data ? { text: vi.report.badgeTasks(diary.data.due), tone: 'info' } : null;
      case 'yield':
        return current ? { text: vi.catalog.seasonKind[current.kind], tone: 'neutral' } : null;
      case 'sales':
        return sales.data ? { text: compactMoney(sales.data.revenue), tone: 'ok' } : null;
      case 'ledger':
        if (!ledger.data) return null;
        return BigInt(ledger.data.profit) >= 0n
          ? { text: vi.report.badgeProfit, tone: 'ok' }
          : { text: vi.report.badgeLoss, tone: 'warn' };
      default:
        return null;
    }
  };
  const exportAll = async () => {
    setBusy(true);
    setMsg(null);
    try {
      const name = await downloadAndOpen(
        getReportExportUrl(current ? { seasonId: current.seasonId } : undefined),
        'bao-cao-htx.xlsx',
      );
      setMsg({ ok: true, text: vi.report.exported(name) });
    } catch {
      setMsg({ ok: false, text: vi.report.exportFailed });
    } finally {
      setBusy(false);
    }
  };
  const rows = menuRows(tab, query);
  return (
    <Screen
      bar={
        <AppBar
          title={vi.report.title}
          sub={vi.report.sub(
            home.data?.htxName ?? '',
            current ? seasonLabel(current) : vi.report.noSeason,
          )}
        />
      }
      footer={
        <Button title={vi.report.exportAll} onPress={() => void exportAll()} loading={busy} />
      }
    >
      {msg ? msg.ok ? <Strip text={msg.text} /> : <ErrorBanner text={msg.text} /> : null}
      <TextField
        label={vi.report.search}
        placeholder={vi.report.search}
        value={query}
        onChangeText={setQuery}
      />
      {query.trim() ? null : (
        <Chips<ReportTab>
          options={(['production', 'business', 'stock'] as const).map((t) => ({
            value: t,
            label: vi.report.tabs[t],
          }))}
          value={tab}
          onChange={setTab}
        />
      )}
      {rows.length === 0 ? <Empty text={vi.report.noMatch} /> : null}
      {rows.map((m) => {
        const b = badge(m.key);
        return (
          <Pressable
            key={m.key}
            accessibilityRole="button"
            onPress={() => router.push(m.path as never)}
            style={{
              backgroundColor: color.surface,
              borderRadius: radius.lg,
              padding: space[3],
              flexDirection: 'row',
              alignItems: 'center',
              gap: space[2],
            }}
          >
            <View style={{ flex: 1, gap: 2 }}>
              <Text style={s.checkLabel}>{vi.report.menu[m.key].title}</Text>
              <Text style={s.muted}>{vi.report.menu[m.key].sub}</Text>
            </View>
            {b ? <Badge text={b.text} tone={b.tone} /> : null}
            <Text style={[s.muted, { fontSize: 20 }]}>›</Text>
          </Pressable>
        );
      })}
    </Screen>
  );
}
