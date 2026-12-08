import { useState, type ReactNode } from 'react';
import { Pressable, Text, View, type LayoutChangeEvent } from 'react-native';
import Svg, { Line, Polyline, Rect } from 'react-native-svg';
import type { SeasonWindow } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, radius, space } from '@htx/ui-tokens';
import { Chips, s } from '@/components/production';
import { Card, Empty } from '@/components/ui';
import { linePoints, seasonLabel } from '@/logic/report';

/**
 * Biểu đồ của báo cáo HTX (FN-30) vẽ bằng react-native-svg có sẵn, không thêm thư viện biểu đồ (kế hoạch G8). Không
 * có dữ liệu thì hiện "Chưa có dữ liệu" (luồng ngoại lệ).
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

/** Biểu đồ đường: nhiều chuỗi chung trục, vạch dọc "Hôm nay" khi có. */
export function LineChart({
  series,
  max,
  height = 140,
  marker,
}: {
  series: readonly Series[];
  max: bigint;
  height?: number;
  marker?: number;
}) {
  const [w, onLayout] = useWidth();
  const n = Math.max(...series.map((x) => x.values.length), 0);
  if (n === 0) return <Empty text={vi.report.empty} />;
  const mx = marker !== undefined && marker >= 0 && n > 1 ? (marker * w) / (n - 1) : null;
  return (
    <View onLayout={onLayout} style={{ height }}>
      {w > 0 ? (
        <Svg width={w} height={height}>
          <Line
            x1={0}
            y1={height - 1}
            x2={w}
            y2={height - 1}
            stroke={color.divider}
            strokeWidth={1}
          />
          {mx !== null ? (
            <Line
              x1={mx}
              y1={0}
              x2={mx}
              y2={height}
              stroke={color.textDisabled}
              strokeWidth={1}
              strokeDasharray="3 3"
            />
          ) : null}
          {series.map((x, i) => (
            <Polyline
              key={i}
              points={linePoints(x.values, max, w, height - 4)}
              fill="none"
              stroke={x.tone}
              strokeWidth={x.dashed ? 2 : 3}
              {...(x.dashed ? { strokeDasharray: '6 4' } : {})}
            />
          ))}
        </Svg>
      ) : null}
    </View>
  );
}

/** Cột dọc (theo tháng, theo tuần); value 0..1. */
export function Columns({
  items,
  height = 120,
}: {
  items: readonly { label: string; value: number; tone?: string }[];
  height?: number;
}) {
  const [w, onLayout] = useWidth();
  if (items.length === 0) return <Empty text={vi.report.empty} />;
  const slot = w / items.length;
  return (
    <View>
      <View onLayout={onLayout} style={{ height }}>
        {w > 0 ? (
          <Svg width={w} height={height}>
            {items.map((it, i) => {
              const h = Math.max(it.value * (height - 2), it.value > 0 ? 2 : 0);
              return (
                <Rect
                  key={i}
                  x={i * slot + slot * 0.2}
                  y={height - h}
                  width={slot * 0.6}
                  height={h}
                  rx={2}
                  fill={it.tone ?? color.primary}
                />
              );
            })}
          </Svg>
        ) : null}
      </View>
      <View style={{ flexDirection: 'row' }}>
        {items.map((it, i) => (
          <Text
            key={i}
            style={[s.muted, { flex: 1, textAlign: 'center', fontSize: 11 }]}
            numberOfLines={1}
          >
            {it.label}
          </Text>
        ))}
      </View>
    </View>
  );
}

/** Thanh ngang một dòng: tên, thanh 0..1, số bên phải. */
export function BarRow({
  label,
  value,
  text,
  tone = color.primary,
  sub,
}: {
  label: string;
  value: number;
  text: string;
  tone?: string;
  sub?: string;
}) {
  return (
    <View style={{ gap: space[1] }}>
      <View style={[s.row, { justifyContent: 'space-between' }]}>
        <Text style={[s.strong, { flex: 1 }]} numberOfLines={1}>
          {label}
        </Text>
        <Text style={s.muted}>{text}</Text>
      </View>
      <Track parts={[{ value, tone }]} />
      {sub ? <Text style={s.muted}>{sub}</Text> : null}
    </View>
  );
}

/** Thanh nằm ngang ghép nhiều phần (xếp chồng). */
export function Track({ parts }: { parts: readonly { value: number; tone: string }[] }) {
  const rest = Math.max(0, 1 - parts.reduce((a, p) => a + p.value, 0));
  return (
    <View
      style={{
        flexDirection: 'row',
        height: 8,
        borderRadius: radius.sm,
        overflow: 'hidden',
        backgroundColor: color.neutralSoft,
      }}
    >
      {parts.map((p, i) => (
        <View key={i} style={{ flex: p.value, backgroundColor: p.tone }} />
      ))}
      <View style={{ flex: rest }} />
    </View>
  );
}

export function Legend({
  items,
}: {
  items: readonly { tone: string; text: string; dashed?: boolean }[];
}) {
  return (
    <View style={[s.row, { flexWrap: 'wrap', gap: space[3] }]}>
      {items.map((it) => (
        <View key={it.text} style={[s.row, { gap: space[1] }]}>
          <View
            style={{
              width: 14,
              height: it.dashed ? 0 : 10,
              borderRadius: it.dashed ? 0 : 5,
              backgroundColor: it.dashed ? undefined : it.tone,
              borderTopWidth: it.dashed ? 2 : 0,
              borderStyle: it.dashed ? 'dashed' : 'solid',
              borderColor: it.tone,
            }}
          />
          <Text style={s.muted}>{it.text}</Text>
        </View>
      ))}
    </View>
  );
}

/** Ô số liệu: nhãn, số lớn, dòng phụ. */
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
    <Card style={{ flexBasis: '47%', flexGrow: 1, gap: space[1] }}>
      <Text style={s.muted}>{label}</Text>
      <Text style={[s.checkLabel, tone ? { color: tone } : null]}>{value}</Text>
      {sub ? <Text style={s.muted}>{sub}</Text> : null}
    </Card>
  );
}

export function KpiRow({ children }: { children: ReactNode }) {
  return <View style={[s.row, { flexWrap: 'wrap', gap: space[2] }]}>{children}</View>;
}

/** Khung có tiêu đề cho một khối biểu đồ. */
export function Panel({
  title,
  sub,
  right,
  children,
}: {
  title: string;
  sub?: string;
  right?: ReactNode;
  children: ReactNode;
}) {
  return (
    <Card style={{ gap: space[2] }}>
      <View style={[s.row, { justifyContent: 'space-between' }]}>
        <View style={{ flex: 1 }}>
          <Text style={s.checkLabel}>{title}</Text>
          {sub ? <Text style={s.muted}>{sub}</Text> : null}
        </View>
        {right}
      </View>
      {children}
    </Card>
  );
}

/** Chip chọn vụ của báo cáo (vụ có kế hoạch + vụ đang chạy). */
export function SeasonChips({
  seasons,
  value,
  onChange,
}: {
  seasons: readonly SeasonWindow[];
  value: string;
  onChange: (id: string) => void;
}) {
  if (seasons.length <= 1) return null;
  return (
    <Chips<string>
      options={seasons.map((w) => ({ value: w.seasonId, label: seasonLabel(w) }))}
      value={value}
      onChange={onChange}
    />
  );
}

/** Nút nhỏ trên thanh trên (Xuất PDF). */
export function BarAction({
  title,
  onPress,
  busy,
}: {
  title: string;
  onPress: () => void;
  busy?: boolean;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      disabled={busy}
      style={{ paddingHorizontal: space[2], paddingVertical: space[1], opacity: busy ? 0.5 : 1 }}
    >
      <Text style={[s.strong, { color: color.primary }]}>{title}</Text>
    </Pressable>
  );
}
