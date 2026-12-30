import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { getReportExportUrl } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { BarRow, Columns, Kpi, KpiRow, Panel, PanelRow, SeasonChips } from '@/components/charts';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, ErrorBanner, GhostButton, LoadError, Loading, Strip } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useConsumptionReport, useReportSeasons } from '@/hooks/useReport';
import { downloadAndOpen } from '@/lib/download';
import { dmy } from '@/logic/production';
import { compactMoney } from '@/logic/money';
import { consumptionView, planAmount, seasonLabel } from '@/logic/report';

/**
 * Vật tư tiêu thụ theo vụ (BCTieuThu, FN-17 B5; Diệu chốt 10/12 mở lại G5-08): giá trị đã dùng theo giá bình quân phiếu
 * nhập Mua, so với định mức của các bước đã đến hạn, theo vật tư (vạch đen = định mức), theo tháng, theo kế hoạch. Chạm
 * một kế hoạch để xem 3 số Định mức / Đã xuất / Nhật ký (TieuThuKeHoach).
 */
export default function BCTieuThu() {
  const t = vi.report.consumption;
  const home = useHome();
  const seasons = useReportSeasons();
  const [seasonId, setSeasonId] = useState<string | null>(null);
  const q = useConsumptionReport({ seasonId });
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const v = consumptionView(r);
  const exportExcel = async () => {
    setBusy(true);
    setMsg(null);
    try {
      const name = await downloadAndOpen(
        getReportExportUrl({ seasonId: r.season.seasonId }),
        'bao-cao-htx.xlsx',
      );
      setMsg({ ok: true, text: vi.report.exported(name) });
    } catch {
      setMsg({ ok: false, text: vi.report.exportFailed });
    } finally {
      setBusy(false);
    }
  };
  const devTone = v.over ? color.danger : color.primary;
  return (
    <ReportScreen
      title={t.title}
      sub={t.sub(home.data?.htxName ?? '', seasonLabel(r.season))}
      tabs={
        <SeasonChips
          seasons={seasons.data?.items ?? []}
          value={r.season.seasonId}
          onChange={setSeasonId}
        />
      }
      footer={
        <View style={st.foot}>
          <View style={st.half}>
            <GhostButton
              title={t.exportExcel}
              onPress={() => {
                if (!busy) void exportExcel();
              }}
            />
          </View>
          <View style={st.half}>
            <Button title={t.toIssues} onPress={() => router.push('/DSPhieuXuat')} />
          </View>
        </View>
      }
    >
      {msg ? msg.ok ? <Strip text={msg.text} /> : <ErrorBanner text={msg.text} /> : null}
      <KpiRow>
        <Kpi
          label={t.value}
          value={compactMoney(r.value, true)}
          sub={t.valueSub(dmy(r.asOf), r.planCount)}
        />
        <Kpi
          label={t.deviation}
          value={r.deviationPct === undefined ? '—' : t.deviationValue(r.deviationPct)}
          sub={v.devSub}
          tone={r.deviationPct === undefined ? undefined : devTone}
        />
      </KpiRow>
      {r.unpriced.length > 0 ? <Strip text={t.unpriced(r.unpriced.join(', '))} /> : null}
      <Panel title={t.byMaterial} sub={t.normMark}>
        {v.items.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {v.items.map((m) => (
          <BarRow
            key={m.id}
            label={m.name}
            value={m.value}
            marker={m.marker}
            text={m.text}
            sub={m.sub}
          />
        ))}
      </Panel>
      <Panel title={t.byMonth} sub={t.millionUnit}>
        <Columns
          items={r.byMonth.map((m, i) => ({
            label: t.month(m.month),
            value: v.months[i]?.value ?? 0,
            text: compactMoney(m.value),
          }))}
        />
      </Panel>
      <Panel title={t.byPlan}>
        {r.byPlan.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {r.byPlan.map((p, i) => (
          <Pressable
            key={p.planId}
            accessibilityRole="button"
            accessibilityHint={t.planHint}
            onPress={() =>
              router.push({ pathname: '/TieuThuKeHoach', params: { planId: p.planId } })
            }
          >
            <PanelRow
              first={i === 0}
              title={t.planTitle(p.cropName, p.varietyName, planAmount(p))}
              sub={t.planSteps(p.steps)}
              value={compactMoney(p.value)}
            />
          </Pressable>
        ))}
      </Panel>
    </ReportScreen>
  );
}

const st = StyleSheet.create({
  foot: { flexDirection: 'row', gap: space[3] },
  half: { flex: 1 },
});
