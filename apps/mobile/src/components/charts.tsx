import { useState, type ReactNode } from 'react';
import {
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  View,
  type LayoutChangeEvent,
} from 'react-native';
import Svg, { Circle, G, Line, Path, Polyline, Rect } from 'react-native-svg';
import type { SeasonWindow } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Empty, cardShadow, fonts } from '@/components/ui';
import { linePoints, seasonLabel } from '@/logic/report';

/**
 * Biểu đồ của báo cáo HTX (FN-30) vẽ bằng react-native-svg có sẵn, không thêm thư viện biểu đồ (kế hoạch G8). Không
 * có dữ liệu thì hiện "Chưa có dữ liệu" (luồng ngoại lệ). Kiểu theo admin.css: .pnl, .pt, .hero, .hb, .lg, .tabs.
 */

/** Đo bề rộng thật của khung để vẽ SVG đúng tỷ lệ. */
function useWidth(): [number, (e: LayoutChangeEvent) => void] {
  const [w, setW] = useState(0);
  return [w, (e) => setW(Math.round(e.nativeEvent.layout.width))];
}

export interface Series {
  values: readonly (string | null)[];
  tone: string;
  dashed?: boolean;
}

const PAD = 6;
const GRID = [0, 0.5, 1] as const;

/** Tách chuỗi "x,y x,y" của linePoints thành tọa độ để vẽ vùng tô và chấm. */
function coords(points: string): { x: number; y: number }[] {
  return points
    .split(' ')
    .filter(Boolean)
    .map((p) => {
      const [x, y] = p.split(',').map(Number);
      return { x: (x ?? 0) + PAD, y: (y ?? 0) + PAD };
    });
}

/**
 * Mô tả biểu đồ cho trình đọc màn hình: có `summary` thì đọc như một ảnh; không có thì ẩn phần vẽ, vì số liệu đã có ở
 * chữ quanh biểu đồ (số lớn đầu khung, nhãn trục).
 */
function chartA11y(summary: string | undefined) {
  return summary
    ? { accessible: true, accessibilityRole: 'image' as const, accessibilityLabel: summary }
    : {
        accessibilityElementsHidden: true,
        importantForAccessibility: 'no-hide-descendants' as const,
      };
}

/** Biểu đồ đường: lưới ngang, vùng tô dưới đường thực tế, chấm trên điểm, vạch dọc "Hôm nay" khi có. */
export function LineChart({
  series,
  max,
  height = 150,
  marker,
  summary,
}: {
  series: readonly Series[];
  max: bigint;
  height?: number;
  marker?: number;
  /** Câu tóm tắt cho trình đọc màn hình; bỏ trống khi số liệu đã có ở chữ quanh biểu đồ. */
  summary?: string;
}) {
  const [w, onLayout] = useWidth();
  const n = Math.max(...series.map((x) => x.values.length), 0);
  if (n === 0) return <Empty text={vi.report.empty} />;
  const iw = Math.max(w - PAD * 2, 0);
  const ih = height - PAD * 2;
  const mx = marker !== undefined && marker >= 0 && n > 1 ? PAD + (marker * iw) / (n - 1) : null;
  return (
    <View onLayout={onLayout} style={{ height }} {...chartA11y(summary)}>
      {w > 0 ? (
        <Svg width={w} height={height}>
          {GRID.map((g) => (
            <Line
              key={g}
              x1={0}
              y1={PAD + ih * g}
              x2={w}
              y2={PAD + ih * g}
              stroke={color.divider}
              strokeWidth={1}
            />
          ))}
          {mx !== null ? (
            <Line
              x1={mx}
              y1={0}
              x2={mx}
              y2={height}
              stroke={color.textDisabled}
              strokeWidth={1}
              strokeDasharray="2 3"
            />
          ) : null}
          {series.map((x, i) => {
            const pts = coords(linePoints(x.values, max, iw, ih));
            const str = pts.map((p) => `${p.x},${p.y}`).join(' ');
            const first = pts[0];
            const last = pts[pts.length - 1];
            if (x.dashed || !first || !last) {
              return (
                <Polyline
                  key={i}
                  points={str}
                  fill="none"
                  stroke={x.tone}
                  strokeWidth={2}
                  strokeDasharray="5 4"
                />
              );
            }
            const area = `M${first.x},${PAD + ih} L${str.replace(/ /g, ' L')} L${last.x},${PAD + ih} Z`;
            return (
              <G key={i}>
                <Path d={area} fill={x.tone} opacity={0.12} />
                <Polyline
                  points={str}
                  fill="none"
                  stroke={x.tone}
                  strokeWidth={2.5}
                  strokeLinejoin="round"
                  strokeLinecap="round"
                />
                {pts.map((p, k) => (
                  <Circle
                    key={k}
                    cx={p.x}
                    cy={p.y}
                    r={k === pts.length - 1 ? 5 : 4}
                    fill={x.tone}
                    stroke={color.surface}
                    strokeWidth={2}
                  />
                ))}
              </G>
            );
          })}
        </Svg>
      ) : null}
    </View>
  );
}

/**
 * Cột dọc (theo tháng, theo tuần); value 0..1, text là số nhỏ trên đầu cột. Trình đọc màn hình đọc cả khung một lần:
 * từng cột "nhãn số" (hoặc `summary` nếu truyền), không đọc rời số trên cột và nhãn trục.
 */
export function Columns({
  items,
  height = 96,
  summary,
}: {
  items: readonly { label: string; value: number; tone?: string; text?: string }[];
  height?: number;
  summary?: string;
}) {
  const [w, onLayout] = useWidth();
  if (items.length === 0) return <Empty text={vi.report.empty} />;
  const slot = w / items.length;
  const labelled = items.some((it) => it.text);
  const read =
    summary ?? items.map((it) => [it.label, it.text].filter(Boolean).join(' ')).join(', ');
  return (
    <View style={{ gap: space[1] }} {...chartA11y(read)}>
      {labelled ? (
        <View style={cs.axisRow}>
          {items.map((it, i) => (
            <Text key={i} style={cs.colValue} numberOfLines={1}>
              {it.text ?? ''}
            </Text>
          ))}
        </View>
      ) : null}
      <View onLayout={onLayout} style={{ height }}>
        {w > 0 ? (
          <Svg width={w} height={height}>
            {items.map((it, i) => {
              const h = Math.max(it.value * height, 2);
              return (
                <Rect
                  key={i}
                  x={i * slot + 5}
                  y={height - h}
                  width={Math.max(slot - 10, 2)}
                  height={h}
                  rx={4}
                  fill={it.value > 0 ? (it.tone ?? color.primary) : color.border}
                />
              );
            })}
          </Svg>
        ) : null}
      </View>
      <View style={cs.axisRow}>
        {items.map((it, i) => (
          <Text key={i} style={cs.axis} numberOfLines={1}>
            {it.label}
          </Text>
        ))}
      </View>
    </View>
  );
}

/**
 * Thanh ngang một dòng (.hb): tên 110px, thanh 14px, số đậm bên phải; dòng phụ bên dưới khi có. `marker` (0..1) vẽ vạch
 * đen dọc, ví dụ định mức ở BCTieuThu.
 */
export function BarRow({
  label,
  value,
  text,
  tone = color.primary,
  sub,
  marker,
}: {
  label: string;
  value: number;
  text: string;
  tone?: string;
  sub?: string | undefined;
  marker?: number | undefined;
}) {
  const pct = `${Math.round(Math.min(Math.max(value, 0), 1) * 100)}%` as const;
  const mark =
    marker === undefined
      ? null
      : (`${Math.round(Math.min(Math.max(marker, 0), 1) * 100)}%` as const);
  return (
    <View style={{ gap: 2 }}>
      <View style={cs.hb}>
        <Text style={cs.hbName} numberOfLines={1}>
          {label}
        </Text>
        <View style={cs.hbTrack}>
          <View style={[cs.hbFill, { width: pct, backgroundColor: tone }]} />
          {mark ? <View style={[cs.hbMark, { left: mark }]} /> : null}
        </View>
        <Text style={cs.hbValue}>{text}</Text>
      </View>
      {sub ? <Text style={cs.hbSub}>{sub}</Text> : null}
    </View>
  );
}

/** Thanh nằm ngang ghép nhiều phần (xếp chồng, .sb). */
export function Track({ parts }: { parts: readonly { value: number; tone: string }[] }) {
  const rest = Math.max(0, 1 - parts.reduce((a, p) => a + p.value, 0));
  return (
    <View style={cs.track}>
      {parts.map((p, i) => (
        <View key={i} style={{ flex: p.value, backgroundColor: p.tone }} />
      ))}
      <View style={{ flex: rest }} />
    </View>
  );
}

/** Chú giải (.lg): ô màu 12px bo 3, nét đứt cho đường kế hoạch. */
export function Legend({
  items,
}: {
  items: readonly { tone: string; text: string; dashed?: boolean }[];
}) {
  return (
    <View style={cs.legend}>
      {items.map((it) => (
        <View key={it.text} style={cs.legendItem}>
          <View
            style={
              it.dashed
                ? [cs.legendDash, { borderColor: it.tone }]
                : [cs.legendBox, { backgroundColor: it.tone }]
            }
          />
          <Text style={cs.legendText}>{it.text}</Text>
        </View>
      ))}
    </View>
  );
}

/** Ô số liệu (.kp): nhãn nhỏ, số 17 đậm. */
export function Kpi({
  label,
  value,
  sub,
  tone,
}: {
  label: string;
  value: string;
  sub?: string;
  tone?: string;
}) {
  return (
    <View style={cs.kpi}>
      <Text style={cs.kpiLabel}>{label}</Text>
      <Text style={[cs.kpiValue, tone ? { color: tone } : null]}>{value}</Text>
      {sub ? <Text style={cs.kpiLabel}>{sub}</Text> : null}
    </View>
  );
}

export function KpiRow({ children }: { children: ReactNode }) {
  return <View style={cs.kpiRow}>{children}</View>;
}

/** Ghi chú xám (.note) trong khung. */
export function Note({ text }: { text: string }) {
  return <Text style={cs.note}>{text}</Text>;
}

/** Số lớn (.hero): số 34 đậm, đơn vị xám, thay đổi xanh (giảm thì đỏ). */
export function Hero({
  value,
  unit,
  delta,
  down = false,
}: {
  value: string;
  unit?: string | undefined;
  delta?: string | undefined;
  down?: boolean;
}) {
  return (
    <View style={cs.hero}>
      <Text style={cs.heroN}>{value}</Text>
      {unit ? <Text style={cs.heroU}>{unit}</Text> : null}
      {delta ? <Text style={[cs.delta, down && { color: color.danger }]}>{delta}</Text> : null}
    </View>
  );
}

/** Khung có tiêu đề cho một khối biểu đồ (.pnl, tiêu đề .pt: tên đậm 15, chú thích 13 bên phải). */
export function Panel({
  title,
  sub,
  right,
  children,
}: {
  title?: string;
  sub?: string;
  right?: ReactNode;
  children: ReactNode;
}) {
  return (
    <View style={cs.panel}>
      {title || sub || right ? (
        <View style={cs.pt}>
          <Text style={cs.ptTitle}>{title ?? ''}</Text>
          {sub ? <Text style={cs.ptSub}>{sub}</Text> : null}
          {right}
        </View>
      ) : null}
      {children}
    </View>
  );
}

/** Dòng trong khung (.kv/.pr): tên đậm, dòng phụ xám, số bên phải; vạch ngăn trừ dòng đầu. */
export function PanelRow({
  title,
  sub,
  value,
  tone,
  subTone,
  first = false,
}: {
  title: string;
  sub?: string | undefined;
  value?: string | undefined;
  tone?: string | undefined;
  subTone?: string | undefined;
  first?: boolean;
}) {
  return (
    <View style={[cs.prow, !first && cs.prowLine]}>
      <View style={cs.prowText}>
        <Text style={cs.prowTitle}>{title}</Text>
        {sub ? <Text style={[cs.ptSub, subTone ? { color: subTone } : null]}>{sub}</Text> : null}
      </View>
      {value ? <Text style={[cs.prowValue, tone ? { color: tone } : null]}>{value}</Text> : null}
    </View>
  );
}

/** Dòng bảng trong khung (.kv nhiều cột): cột đầu giãn, các cột số 72px canh phải; dòng đầu là tiêu đề xám. */
export function TableRow({
  cells,
  head = false,
  first = false,
  tones,
  colWidth = 72,
  strong = false,
}: {
  cells: readonly string[];
  head?: boolean;
  first?: boolean;
  tones?: readonly (string | undefined)[];
  /** Bề rộng mỗi cột số (px). */
  colWidth?: number;
  /** Dòng tổng: chữ đậm. */
  strong?: boolean;
}) {
  return (
    <View style={[cs.prow, !first && cs.prowLine]}>
      {cells.map((c, i) => (
        <Text
          key={i}
          style={[
            i === 0 ? cs.tdFirst : [cs.td, { width: colWidth }],
            head ? cs.th : i === 0 || strong ? cs.prowTitle : cs.tdValue,
            tones?.[i] ? { color: tones[i] } : null,
          ]}
        >
          {c}
        </Text>
      ))}
    </View>
  );
}

/** Ô số liệu lớn (.st): nhãn, số 26 xanh đậm, dòng phụ; đặt trong StatGrid (2 cột). */
export function StatTile({
  label,
  value,
  sub,
  tone = color.primary,
}: {
  label: string;
  value: string;
  sub?: string | undefined;
  tone?: string;
}) {
  return (
    <View style={cs.stat}>
      <Text style={cs.statLabel}>{label}</Text>
      <Text style={[cs.statValue, { color: tone }]}>{value}</Text>
      {sub ? <Text style={cs.ptSub}>{sub}</Text> : null}
    </View>
  );
}

export function StatGrid({ children }: { children: ReactNode }) {
  return <View style={cs.statGrid}>{children}</View>;
}

/** Nút kiểu tab (.tab) trên dải trắng dưới thanh trên. */
export function TabButton({
  title,
  on = false,
  onPress,
  disabled = false,
}: {
  title: string;
  on?: boolean;
  onPress: () => void;
  disabled?: boolean;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ selected: on, disabled }}
      disabled={disabled}
      hitSlop={4}
      onPress={onPress}
      style={[cs.tab, on && cs.tabOn, disabled && { opacity: 0.5 }]}
    >
      <Text style={[cs.tabText, on && cs.tabTextOn]}>{title}</Text>
    </Pressable>
  );
}

/** Dải tab trắng dưới thanh trên (.tabs): cuộn ngang, viền dưới. */
export function TabStrip({ children }: { children: ReactNode }) {
  return (
    <View style={cs.strip}>
      <ScrollView
        horizontal
        showsHorizontalScrollIndicator={false}
        contentContainerStyle={cs.stripRow}
      >
        {children}
      </ScrollView>
    </View>
  );
}

/** Tab chọn vụ của báo cáo (vụ có kế hoạch + vụ đang chạy). */
export function SeasonChips({
  seasons,
  value,
  onChange,
}: {
  seasons: readonly SeasonWindow[];
  value: string;
  onChange: (id: string) => void;
}) {
  if (seasons.length === 0) return null;
  return (
    <View style={cs.tabRow}>
      {seasons.map((w) => (
        <TabButton
          key={w.seasonId}
          title={seasonLabel(w)}
          on={w.seasonId === value}
          onPress={() => onChange(w.seasonId)}
        />
      ))}
    </View>
  );
}

/** Nút "Xuất PDF" (kiểu .tab trên dải tab của báo cáo). */
export function BarAction({
  title,
  onPress,
  busy,
}: {
  title: string;
  onPress: () => void;
  busy?: boolean;
}) {
  return <TabButton title={title} onPress={onPress} disabled={busy ?? false} />;
}

const cs = StyleSheet.create({
  axisRow: { flexDirection: 'row' },
  axis: {
    flex: 1,
    textAlign: 'center',
    fontSize: fontSize.chartLabel,
    color: color.textMuted,
    fontFamily: fonts.bold,
  },
  colValue: {
    flex: 1,
    textAlign: 'center',
    fontSize: fontSize.chartLabel,
    color: color.text,
    fontFamily: fonts.bold,
  },
  hb: { flexDirection: 'row', alignItems: 'center', gap: space[2], minHeight: 22 },
  hbName: { width: 110, fontSize: fontSize.small, color: color.text, fontFamily: fonts.regular },
  hbTrack: {
    flex: 1,
    height: 14,
    backgroundColor: color.neutralSoft,
    borderTopRightRadius: 4,
    borderBottomRightRadius: 4,
    overflow: 'hidden',
  },
  hbFill: { height: 14, borderTopRightRadius: 4, borderBottomRightRadius: 4 },
  hbMark: {
    position: 'absolute',
    top: 0,
    bottom: 0,
    width: 2,
    marginLeft: -1,
    backgroundColor: color.text,
  },
  hbValue: {
    minWidth: 44,
    textAlign: 'right',
    fontSize: fontSize.small,
    color: color.text,
    fontFamily: fonts.bold,
  },
  hbSub: {
    marginLeft: 118,
    fontSize: fontSize.caption,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  track: {
    flexDirection: 'row',
    height: 12,
    borderRadius: radius.sm,
    overflow: 'hidden',
    backgroundColor: color.neutralSoft,
  },
  legend: { flexDirection: 'row', flexWrap: 'wrap', columnGap: 14, rowGap: space[1] },
  legendItem: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  legendBox: { width: 12, height: 12, borderRadius: 3 },
  legendDash: { width: 14, height: 0, borderTopWidth: 2, borderStyle: 'dashed' },
  legendText: { fontSize: fontSize.caption, color: color.textSecondary, fontFamily: fonts.regular },
  kpiRow: { flexDirection: 'row', flexWrap: 'wrap', gap: space[2] },
  kpi: {
    flexBasis: '30%',
    flexGrow: 1,
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    padding: 10,
    ...cardShadow,
  },
  kpiLabel: {
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.textMuted,
    fontFamily: fonts.bold,
  },
  kpiValue: {
    fontSize: 17,
    lineHeight: 22,
    letterSpacing: -0.3,
    color: color.text,
    fontFamily: fonts.heavy,
  },
  hero: { flexDirection: 'row', alignItems: 'baseline', flexWrap: 'wrap', columnGap: space[2] },
  heroN: {
    fontSize: fontSize.display,
    lineHeight: 38,
    letterSpacing: -1,
    color: color.text,
    fontFamily: fonts.heavy,
  },
  heroU: { fontSize: 15, color: color.textMuted, fontFamily: fonts.regular },
  delta: { fontSize: fontSize.caption, color: color.primary, fontFamily: fonts.bold },
  panel: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    paddingVertical: space[3],
    paddingHorizontal: 14,
    gap: space[2],
    ...cardShadow,
  },
  pt: { flexDirection: 'row', alignItems: 'baseline', justifyContent: 'space-between', gap: 8 },
  ptTitle: { flexShrink: 1, fontSize: 15, color: color.text, fontFamily: fonts.bold },
  ptSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  prow: { flexDirection: 'row', alignItems: 'center', gap: 10, paddingVertical: 9 },
  prowLine: { borderTopWidth: 1, borderTopColor: color.divider },
  prowText: { flex: 1, minWidth: 0 },
  prowTitle: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  prowValue: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  note: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  tdFirst: { flex: 1 },
  td: { textAlign: 'right' },
  th: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  tdValue: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.regular },
  statGrid: { flexDirection: 'row', flexWrap: 'wrap', gap: 10 },
  stat: {
    flexBasis: '46%',
    flexGrow: 1,
    gap: 2,
    paddingVertical: space[3],
    paddingHorizontal: 14,
    borderRadius: 16,
    borderWidth: 1,
    borderColor: color.primarySoft,
    backgroundColor: color.surface,
  },
  statLabel: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.bold },
  statValue: { fontSize: 26, lineHeight: 30, letterSpacing: -0.8, fontFamily: fonts.heavy },
  strip: {
    backgroundColor: color.surface,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
  stripRow: { gap: space[2], paddingHorizontal: space[4], paddingVertical: space[2] },
  tabRow: { flexDirection: 'row', gap: space[2] },
  tab: {
    height: 40,
    minWidth: size.touchTarget,
    paddingHorizontal: 14,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: color.border,
    backgroundColor: color.surface,
    justifyContent: 'center',
  },
  tabOn: { backgroundColor: color.primary, borderColor: color.primary },
  tabText: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.bold },
  tabTextOn: { color: color.textOnPrimary },
});
