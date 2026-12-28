import { StyleSheet, Text, View } from 'react-native';
import Svg, { Circle, G, Path, Polyline } from 'react-native-svg';
import type { PriceItem, PriceTrend } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, space } from '@htx/ui-tokens';
import { Badge } from '@/components/production';
import { AppBar, Card, Empty, LoadError, Loading, Screen, fonts } from '@/components/ui';
import { usePrices } from '@/hooks/useSales';
import { groupMoneyInput, unitPrice } from '@/logic/money';
import { dmy } from '@/logic/production';
import { sparkline } from '@/logic/sales';

const point = (i: PriceItem) =>
  i.deliveryPoint ? vi.catalog.deliveryPoint[i.deliveryPoint] : null;

const TREND_COLOR: Record<PriceTrend, string> = {
  up: color.primary,
  down: color.danger,
  same: color.textMuted,
};

const CHART_W = 320;
const CHART_H = 96;
const CHART_PAD = 8;

/**
 * Bảng giá phụ phẩm (BangGia, FN-24): giá Admin nhập theo tỉnh của HTX (G6-19, không chọn khu vực); Đang áp dụng /
 * Sắp áp dụng tính theo ngày lúc đọc (AC-01); biến động so với lần trước; 12 lần giá gần nhất. Không có giá thì
 * "Chưa có giá cho khu vực này" (G6-22).
 */
export default function BangGia() {
  const q = usePrices();
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const board = q.data;
  const [main, ...rest] = board.items;
  return (
    <Screen
      bar={
        <AppBar
          title={vi.price.title}
          right={
            board.provinceName ? (
              <View style={st.barBadge}>
                <Badge text={board.provinceName} tone="ok" />
              </View>
            ) : null
          }
        />
      }
    >
      {!main ? <Empty text={vi.price.empty} /> : null}
      {main ? <MainCard item={main} /> : null}
      {rest.length > 0 ? (
        <Card style={st.list}>
          {rest.map((i, n) => (
            <PriceRow key={`${i.byproductId}-${i.deliveryPoint ?? ''}`} item={i} first={n === 0} />
          ))}
        </Card>
      ) : null}
    </Screen>
  );
}

function PriceRow({ item: i, first }: { item: PriceItem; first: boolean }) {
  const sub = i.current
    ? vi.price.rowSub(point(i), dmy(i.current.effectiveOn))
    : i.upcoming
      ? vi.price.rowSub(point(i), dmy(i.upcoming.effectiveOn))
      : vi.price.noneRow;
  return (
    <View style={[st.row, !first && st.rowLine]}>
      <View style={st.rowName}>
        <Text style={st.rowTitle}>{i.name}</Text>
        <Text style={st.rowSub}>{sub}</Text>
      </View>
      <View style={st.rowValue}>
        {i.current ? <Text style={st.rowPrice}>{unitPrice(i.current.price, i.unit)}</Text> : null}
        {i.current && i.trend ? (
          <Text style={[st.trend, { color: TREND_COLOR[i.trend] }]}>{vi.price.trend[i.trend]}</Text>
        ) : null}
        {i.upcoming ? (
          <Badge
            text={
              i.current
                ? `${vi.price.upcoming} · ${dmy(i.upcoming.effectiveOn)}`
                : vi.price.upcoming
            }
            tone="info"
          />
        ) : null}
        {!i.current && !i.upcoming ? <Badge text={vi.price.none} tone="neutral" /> : null}
      </View>
    </View>
  );
}

function Chart({ item: i }: { item: PriceItem }) {
  const pts = sparkline(i.history, CHART_W - CHART_PAD * 2, CHART_H - CHART_PAD * 2);
  const last = (pts.split(' ').at(-1) ?? '').split(',').map(Number);
  const first = i.history[0];
  const end = i.history.at(-1);
  const grid = `M0 ${CHART_H - CHART_PAD}H${CHART_W}M0 ${CHART_H / 2}H${CHART_W}M0 ${CHART_PAD}H${CHART_W}`;
  return (
    <View style={st.chart}>
      <Text style={st.overline}>{vi.price.history(i.history.length)}</Text>
      <Svg width="100%" height={CHART_H} viewBox={`0 0 ${CHART_W} ${CHART_H}`}>
        <Path d={grid} stroke={color.divider} strokeWidth={1} />
        <G x={CHART_PAD} y={CHART_PAD}>
          <Polyline
            points={pts}
            fill="none"
            stroke={color.primary}
            strokeWidth={2.5}
            strokeLinejoin="round"
            strokeLinecap="round"
          />
          {last.length === 2 ? (
            <Circle
              cx={last[0]}
              cy={last[1]}
              r={5}
              fill={color.primary}
              stroke={color.surface}
              strokeWidth={2}
            />
          ) : null}
        </G>
      </Svg>
      {first && end ? (
        <View style={st.axis}>
          <Text style={st.axisText}>{dmy(first.effectiveOn).slice(3)}</Text>
          <Text style={st.axisText}>{dmy(end.effectiveOn).slice(3)}</Text>
        </View>
      ) : null}
    </View>
  );
}

function MainCard({ item: i }: { item: PriceItem }) {
  const p = i.current ?? i.upcoming;
  return (
    <Card style={st.main}>
      <View style={st.mainHead}>
        <Text style={st.mainName}>{i.name}</Text>
        <Badge
          text={i.current ? vi.price.current : i.upcoming ? vi.price.upcoming : vi.price.none}
          tone={i.current ? 'ok' : i.upcoming ? 'info' : 'neutral'}
        />
      </View>
      {p ? (
        <>
          <View style={st.hero}>
            <Text style={st.heroPrice}>{unitPrice(p.price, i.unit)}</Text>
            {point(i) ? <Text style={st.heroUnit}>{point(i)}</Text> : null}
          </View>
          <View style={st.fromRow}>
            <Text style={st.muted}>{vi.price.from(dmy(p.effectiveOn))}</Text>
            {i.current && i.trend ? (
              <Text style={[st.trend, { color: TREND_COLOR[i.trend] }]}>
                {vi.price.trend[i.trend]}
              </Text>
            ) : null}
          </View>
          {p.marketMin && p.marketMax ? (
            <Text style={st.muted}>
              {vi.price.market(groupMoneyInput(p.marketMin), unitPrice(p.marketMax, i.unit))}
            </Text>
          ) : null}
        </>
      ) : (
        <Text style={st.muted}>{vi.price.noneRow}</Text>
      )}
      {i.history.length > 1 ? <Chart item={i} /> : null}
    </Card>
  );
}

const st = StyleSheet.create({
  barBadge: { marginRight: space[2] },
  main: { gap: 10, borderWidth: 2, borderColor: color.brand },
  mainHead: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: space[2],
  },
  mainName: {
    flex: 1,
    fontSize: 18,
    letterSpacing: -0.4,
    color: color.text,
    fontFamily: fonts.heavy,
  },
  hero: { flexDirection: 'row', alignItems: 'baseline', flexWrap: 'wrap', gap: space[2] },
  heroPrice: {
    fontSize: fontSize.display,
    lineHeight: 40,
    letterSpacing: -1.2,
    color: color.primary,
    fontFamily: fonts.heavy,
  },
  heroUnit: { fontSize: 15, color: color.textMuted, fontFamily: fonts.regular },
  fromRow: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    flexWrap: 'wrap',
    gap: space[2],
  },
  muted: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  trend: { fontSize: fontSize.caption, fontFamily: fonts.bold },
  chart: { gap: 6, marginTop: space[1] },
  overline: {
    fontSize: fontSize.small,
    letterSpacing: 1.2,
    color: color.textMuted,
    fontFamily: fonts.bold,
  },
  axis: { flexDirection: 'row', justifyContent: 'space-between' },
  axisText: { fontSize: fontSize.chartLabel, color: color.textMuted, fontFamily: fonts.regular },
  list: { gap: 0, paddingVertical: 2, paddingHorizontal: space[4] },
  row: { flexDirection: 'row', alignItems: 'center', gap: space[3], paddingVertical: space[3] },
  rowLine: { borderTopWidth: 1, borderTopColor: color.divider },
  rowName: { flex: 1, minWidth: 0 },
  rowTitle: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  rowSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  rowValue: { alignItems: 'flex-end', gap: 2 },
  rowPrice: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
});
