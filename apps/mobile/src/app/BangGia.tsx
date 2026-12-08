import { Text, View } from 'react-native';
import Svg, { Polyline } from 'react-native-svg';
import type { PriceItem } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, space } from '@htx/ui-tokens';
import { Badge, s } from '@/components/production';
import { AppBar, Card, Empty, LoadError, Loading, Screen } from '@/components/ui';
import { usePrices } from '@/hooks/useSales';
import { money } from '@/logic/inventory';
import { dmy } from '@/logic/production';
import { priceText, sparkline } from '@/logic/sales';

const point = (i: PriceItem) =>
  i.deliveryPoint ? vi.catalog.deliveryPoint[i.deliveryPoint] : null;

/**
 * Bảng giá phụ phẩm (BangGia, FN-24): giá Admin nhập theo tỉnh của HTX (G6-19, không chọn khu vực); Đang áp dụng /
 * Sắp áp dụng tính theo ngày lúc đọc (AC-01); biến động so với lần trước; 12 lần giá gần nhất. Không có giá thì
 * "Chưa có giá cho khu vực này" (G6-22).
 */
export default function BangGia() {
  const q = usePrices();
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const board = q.data;
  const [main, ...rest] = board.items;
  return (
    <Screen
      bar={
        <AppBar
          title={vi.price.title}
          right={board.provinceName ? <Badge text={board.provinceName} tone="info" /> : null}
        />
      }
    >
      {!main ? <Empty text={vi.price.empty} /> : null}
      {main ? <MainCard item={main} /> : null}
      {rest.map((i) => (
        <View key={`${i.byproductId}-${i.deliveryPoint ?? ''}`} style={[s.item, { gap: space[1] }]}>
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={[s.checkLabel, { flex: 1 }]}>{i.name}</Text>
            {i.current ? (
              <Text style={s.strong}>{money(i.current.price)}</Text>
            ) : (
              <Badge
                text={i.upcoming ? vi.price.upcoming : vi.price.none}
                tone={i.upcoming ? 'info' : 'neutral'}
              />
            )}
          </View>
          <Text style={s.muted}>
            {i.current
              ? vi.price.rowSub(point(i), dmy(i.current.effectiveOn))
              : i.upcoming
                ? vi.price.rowSub(point(i), dmy(i.upcoming.effectiveOn))
                : vi.price.noneRow}
          </Text>
          {i.current && i.trend ? <Text style={s.muted}>{vi.price.trend[i.trend]}</Text> : null}
          {i.current && i.upcoming ? (
            <Badge text={`${vi.price.upcoming} · ${dmy(i.upcoming.effectiveOn)}`} tone="info" />
          ) : null}
        </View>
      ))}
    </Screen>
  );
}

function MainCard({ item: i }: { item: PriceItem }) {
  const p = i.current ?? i.upcoming;
  const w = 280;
  const h = 56;
  return (
    <Card style={{ gap: space[2] }}>
      <View style={[s.row, { justifyContent: 'space-between' }]}>
        <Text style={[s.checkLabel, { flex: 1 }]}>{i.name}</Text>
        <Badge
          text={i.current ? vi.price.current : i.upcoming ? vi.price.upcoming : vi.price.none}
          tone={i.current ? 'ok' : i.upcoming ? 'info' : 'neutral'}
        />
      </View>
      {p ? (
        <>
          <Text style={[s.checkLabel, { fontSize: fontSize.heading }]}>{priceText(p.price)}</Text>
          <Text style={s.muted}>{vi.price.unitPrice(i.unit, point(i))}</Text>
          <Text style={s.muted}>{vi.price.from(dmy(p.effectiveOn))}</Text>
          {i.current && i.trend ? <Text style={s.strong}>{vi.price.trend[i.trend]}</Text> : null}
          {p.marketMin && p.marketMax ? (
            <Text style={s.muted}>
              {vi.price.market(priceText(p.marketMin), priceText(p.marketMax), i.unit)}
            </Text>
          ) : null}
        </>
      ) : (
        <Text style={s.muted}>{vi.price.noneRow}</Text>
      )}
      {i.history.length > 1 ? (
        <>
          <Text style={s.muted}>{vi.price.history(i.history.length)}</Text>
          <Svg width="100%" height={h} viewBox={`0 0 ${w} ${h}`}>
            <Polyline
              points={sparkline(i.history, w, h)}
              fill="none"
              stroke={color.primary}
              strokeWidth={2}
            />
          </Svg>
        </>
      ) : null}
    </Card>
  );
}
