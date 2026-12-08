import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Columns, Panel, SeasonChips } from '@/components/charts';
import { s } from '@/components/production';
import { ReportScreen } from '@/components/ReportScreen';
import { Card, Empty, LoadError, Loading } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useLedgerReport, useReportSeasons } from '@/hooks/useReport';
import { money } from '@/logic/inventory';
import { ledgerView, num, seasonLabel, signedMoney, startPrice, stepPrice } from '@/logic/report';

/**
 * Sổ sách vụ (SoSachVu, FN-30 B7, G8-10, G8-16): Thu = doanh thu hợp đồng chưa hủy của vụ; Chi = vật tư (phiếu nhập
 * kho) + dịch vụ (phiếu dịch vụ chưa hủy). Bấm ± 100 đ để thử giá bán lúa: dòng Bán lúa = sản lượng × giá mô phỏng,
 * không lưu. Lãi mỗi ha qua các vụ.
 */
export default function SoSachVu() {
  const home = useHome();
  const seasons = useReportSeasons();
  const [seasonId, setSeasonId] = useState<string | null>(null);
  const [price, setPrice] = useState<bigint | null>(null);
  const q = useLedgerReport({ seasonId });
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const v = ledgerView(r, price);
  const shown = price ?? startPrice(r);
  const canSimulate = r.mainKg !== undefined;
  const histVals = r.history.map((h) => BigInt(h.profitPerHa));
  const histMax = histVals.reduce((m, x) => (x > m ? x : m), 0n);
  const line = (label: string, sub: string, amount: string, tone?: string) => (
    <View style={[s.row, { justifyContent: 'space-between' }]}>
      <View style={{ flex: 1 }}>
        <Text style={s.strong}>{label}</Text>
        <Text style={s.muted}>{sub}</Text>
      </View>
      <Text style={[s.strong, tone ? { color: tone } : null]}>{amount}</Text>
    </View>
  );
  const changeSeason = (id: string) => {
    setSeasonId(id);
    setPrice(null);
  };
  return (
    <ReportScreen
      title={vi.report.ledger.title}
      sub={vi.report.sub(home.data?.htxName ?? '', seasonLabel(r.season))}
      pdf={() => [
        {
          title: vi.report.ledger.inOut,
          rows: [
            [
              v.simulated
                ? `${vi.report.ledger.revenue} (${vi.report.ledger.simulated})`
                : vi.report.ledger.revenue,
              money(v.revenue),
            ],
            [vi.report.ledger.material, money(v.material)],
            [vi.report.ledger.service, money(v.service)],
            [
              v.profit >= 0n ? vi.report.ledger.profit : vi.report.ledger.loss,
              signedMoney(v.profit.toString()),
            ],
            [vi.report.ledger.perHa(num(r.areaHa)), signedMoney(v.perHa.toString())],
          ],
        },
        {
          title: vi.report.ledger.history,
          rows: r.history.map((h) => [seasonLabel(h), signedMoney(h.profitPerHa)]),
        },
      ]}
    >
      <SeasonChips
        seasons={seasons.data?.items ?? []}
        value={r.season.seasonId}
        onChange={changeSeason}
      />
      <Card style={{ gap: space[2] }}>
        <Text style={s.muted}>{vi.report.ledger.price}</Text>
        <View style={[s.row, { justifyContent: 'space-between' }]}>
          <Step
            label="−"
            a11y={vi.report.ledger.minus}
            disabled={!canSimulate}
            onPress={() => setPrice(stepPrice(shown, -1))}
          />
          <Text style={[s.checkLabel, { fontSize: fontSize.heading }]}>
            {shown > 0n || price !== null ? money(shown) : vi.report.ledger.noPrice}
          </Text>
          <Step
            label="+"
            a11y={vi.report.ledger.plus}
            disabled={!canSimulate}
            onPress={() => setPrice(stepPrice(shown, 1))}
          />
        </View>
        <Text style={s.muted}>{vi.report.ledger.priceHint}</Text>
      </Card>
      <Panel title={vi.report.ledger.inOut}>
        {line(
          v.simulated
            ? `${vi.report.ledger.revenue} (${vi.report.ledger.simulated})`
            : vi.report.ledger.revenue,
          v.simulated && r.mainKg
            ? vi.report.ledger.revenueSim(num(r.mainKg), num(shown.toString()))
            : vi.report.ledger.revenueSub,
          money(v.revenue),
        )}
        {line(vi.report.ledger.material, vi.report.ledger.materialSub, `−${money(v.material)}`)}
        {line(vi.report.ledger.service, vi.report.ledger.serviceSub, `−${money(v.service)}`)}
        <View style={{ height: 1, backgroundColor: color.divider }} />
        {line(
          v.profit >= 0n ? vi.report.ledger.profit : vi.report.ledger.loss,
          vi.report.ledger.perHa(num(r.areaHa)) + ': ' + signedMoney(v.perHa.toString()),
          signedMoney(v.profit.toString()),
          v.profit >= 0n ? color.success : color.danger,
        )}
      </Panel>
      <Panel title={vi.report.ledger.production}>
        {r.production.length === 0 ? <Empty text={vi.report.empty} /> : null}
        {r.production.map((p) => (
          <View key={p.unit} style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.strong}>{vi.catalog.yieldUnit[p.unit]}</Text>
            <Text style={s.strong}>{num(p.quantity)}</Text>
          </View>
        ))}
      </Panel>
      <Panel title={vi.report.ledger.history}>
        <Columns
          items={r.history.map((h, i) => {
            const x = histVals[i] ?? 0n;
            return {
              label: `${seasonLabel(h).split(' ')[0] ?? ''} ${String(h.year).slice(2)}`,
              value: histMax > 0n && x > 0n ? Number((x * 1000n) / histMax) / 1000 : 0,
              tone: x >= 0n ? color.primary : color.danger,
            };
          })}
        />
        {r.history.map((h) => (
          <View key={h.seasonId} style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.muted}>{seasonLabel(h)}</Text>
            <Text style={s.strong}>{signedMoney(h.profitPerHa)}</Text>
          </View>
        ))}
      </Panel>
    </ReportScreen>
  );
}

function Step({
  label,
  a11y,
  onPress,
  disabled,
}: {
  label: string;
  a11y: string;
  onPress: () => void;
  disabled: boolean;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={a11y}
      disabled={disabled}
      onPress={onPress}
      style={{
        width: 48,
        height: 48,
        borderRadius: radius.pill,
        borderWidth: 1,
        borderColor: color.border,
        alignItems: 'center',
        justifyContent: 'center',
        opacity: disabled ? 0.4 : 1,
      }}
    >
      <Text style={[s.checkLabel, { color: color.primary, fontSize: fontSize.title }]}>
        {label}
      </Text>
    </Pressable>
  );
}
