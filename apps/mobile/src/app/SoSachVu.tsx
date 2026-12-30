import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, radius } from '@htx/ui-tokens';
import { Columns, Note, Panel, PanelRow, SeasonChips } from '@/components/charts';
import { ReportScreen } from '@/components/ReportScreen';
import { Empty, LoadError, Loading, fonts } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useLedgerReport, useReportSeasons } from '@/hooks/useReport';
import { money, unitPrice } from '@/logic/money';
import { ledgerView, num, seasonLabel, startPrice, stepPrice } from '@/logic/report';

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
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const r = q.data;
  const v = ledgerView(r, price);
  const shown = price ?? startPrice(r);
  const canSimulate = r.mainKg !== undefined;
  const histVals = r.history.map((h) => BigInt(h.profitPerHa));
  const histMax = histVals.reduce((m, x) => (x > m ? x : m), 0n);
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
              money(v.profit.toString()),
            ],
            [vi.report.ledger.perHa(num(r.areaHa)), money(v.perHa.toString())],
          ],
        },
        {
          title: vi.report.ledger.history,
          rows: r.history.map((h) => [seasonLabel(h), money(h.profitPerHa)]),
        },
      ]}
      tabs={
        <SeasonChips
          seasons={seasons.data?.items ?? []}
          value={r.season.seasonId}
          onChange={changeSeason}
        />
      }
    >
      <Panel title={v.profit >= 0n ? vi.report.ledger.profit : vi.report.ledger.loss}>
        <Text style={[ls.hero, v.profit < 0n && { color: color.danger }]}>
          {money(v.profit.toString())}
        </Text>
        <Note text={`${vi.report.ledger.perHa(num(r.areaHa))}: ${money(v.perHa.toString())}`} />
        <View style={ls.priceRow}>
          <Text style={ls.priceLabel}>{vi.report.ledger.price}</Text>
          <Step
            label="−"
            a11y={vi.report.ledger.minus}
            disabled={!canSimulate}
            onPress={() => setPrice(stepPrice(shown, -1))}
          />
          <Text style={ls.price}>
            {shown > 0n || price !== null
              ? unitPrice(shown, vi.report.ledger.priceUnit)
              : vi.report.ledger.noPrice}
          </Text>
          <Step
            label="+"
            a11y={vi.report.ledger.plus}
            disabled={!canSimulate}
            onPress={() => setPrice(stepPrice(shown, 1))}
          />
        </View>
        <Note text={vi.report.ledger.priceHint} />
      </Panel>
      <Panel title={vi.report.ledger.inOut}>
        <View>
          <PanelRow
            first
            title={
              v.simulated
                ? `${vi.report.ledger.revenue} (${vi.report.ledger.simulated})`
                : vi.report.ledger.revenue
            }
            sub={
              v.simulated && r.mainKg
                ? vi.report.ledger.revenueSim(
                    num(r.mainKg),
                    unitPrice(shown, vi.report.ledger.priceUnit),
                  )
                : vi.report.ledger.revenueSub
            }
            value={money(v.revenue)}
            tone={color.success}
          />
          <PanelRow
            title={vi.report.ledger.material}
            sub={vi.report.ledger.materialSub}
            value={money(-v.material)}
          />
          <PanelRow
            title={vi.report.ledger.service}
            sub={vi.report.ledger.serviceSub}
            value={money(-v.service)}
          />
        </View>
      </Panel>
      <Panel title={vi.report.ledger.production}>
        {r.production.length === 0 ? <Empty text={vi.report.empty} /> : null}
        <View>
          {r.production.map((p, i) => (
            <PanelRow
              key={p.unit}
              first={i === 0}
              title={vi.catalog.yieldUnit[p.unit]}
              value={num(p.quantity)}
            />
          ))}
        </View>
      </Panel>
      <Panel title={vi.report.ledger.history}>
        <Columns
          items={r.history.map((h, i) => {
            const x = histVals[i] ?? 0n;
            return {
              label: `${seasonLabel(h).split(' ')[0] ?? ''} ${String(h.year).slice(2)}`,
              value: histMax > 0n && x > 0n ? Number((x * 1000n) / histMax) / 1000 : 0,
              tone:
                x < 0n
                  ? color.danger
                  : i === r.history.length - 1
                    ? color.primary
                    : color.primaryBorder,
            };
          })}
        />
        <View>
          {r.history.map((h, i) => (
            <PanelRow
              key={h.seasonId}
              first={i === 0}
              title={seasonLabel(h)}
              value={money(h.profitPerHa)}
            />
          ))}
        </View>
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
      style={[ls.step, disabled && { opacity: 0.4 }]}
    >
      <Text style={ls.stepText}>{label}</Text>
    </Pressable>
  );
}

const ls = StyleSheet.create({
  hero: {
    fontSize: 30,
    lineHeight: 36,
    letterSpacing: -0.8,
    color: color.text,
    fontFamily: fonts.heavy,
  },
  priceRow: { flexDirection: 'row', alignItems: 'center', gap: 10, paddingTop: 4 },
  priceLabel: { flex: 1, fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  price: {
    minWidth: 96,
    textAlign: 'center',
    fontSize: 18,
    color: color.text,
    fontFamily: fonts.bold,
  },
  step: {
    width: 44,
    height: 44,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.primaryBorder,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
  },
  stepText: { fontSize: 20, color: color.primary, fontFamily: fonts.heavy },
});
