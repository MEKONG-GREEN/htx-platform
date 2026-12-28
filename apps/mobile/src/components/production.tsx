import { useMemo, useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { todayVn, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { shiftMonth } from '@/logic/calendar';
import { fonts } from './ui';

/** Thành phần dùng chung của màn kế hoạch, nhật ký, sản lượng (G4). */

/** Nhãn trạng thái (Đang làm, Đã lập, Nháp, Chưa lập, Đã chốt, Quá ngày). */
export function Badge({
  text,
  tone = 'neutral',
}: {
  text: string;
  tone?: 'ok' | 'info' | 'warn' | 'danger' | 'neutral';
}) {
  const bg = {
    ok: color.successSoft,
    info: color.secondarySoft,
    warn: color.warningSoft,
    danger: color.dangerSoft,
    neutral: color.neutralSoft,
  }[tone];
  const fg = {
    ok: color.success,
    info: color.secondary,
    warn: color.warning,
    danger: color.danger,
    neutral: color.textMuted,
  }[tone];
  return (
    <View style={[s.badge, { backgroundColor: bg }]}>
      <Text style={[s.badgeText, { color: fg }]}>{text}</Text>
    </View>
  );
}

/** Thanh tiến độ 0..1. */
export function Progress({ value }: { value: number }) {
  return (
    <View style={s.track}>
      <View style={[s.fill, { width: `${Math.round(Math.min(Math.max(value, 0), 1) * 100)}%` }]} />
    </View>
  );
}

/** Thanh bước của trình lập (1. …, 2. …, 3. …). */
export function Wizard({ items, active }: { items: readonly string[]; active: number }) {
  return (
    <View style={s.wizard}>
      {items.map((t, i) => (
        <Text key={t} style={[s.wizardItem, i === active && s.wizardActive]} numberOfLines={1}>
          {t}
        </Text>
      ))}
    </View>
  );
}

/** Nhóm nút chọn một (chip). */
export function Chips<T extends string>({
  options,
  value,
  onChange,
}: {
  /** a11yLabel: câu đọc cho trình đọc màn hình khi nhãn chip chưa đủ nghĩa. */
  options: readonly { value: T; label: string; a11yLabel?: string }[];
  value: T | null;
  onChange: (v: T) => void;
}) {
  return (
    <View style={s.chips}>
      {options.map((o) => (
        <Pressable
          key={o.value}
          accessibilityRole="radio"
          accessibilityLabel={o.a11yLabel ?? o.label}
          accessibilityState={{ selected: o.value === value }}
          onPress={() => onChange(o.value)}
          style={[s.chip, o.value === value && s.chipOn]}
        >
          <Text style={[s.chipText, o.value === value && s.chipTextOn]}>{o.label}</Text>
        </Pressable>
      ))}
    </View>
  );
}

/** Thanh chọn một trong vài lựa chọn ngang nhau (KHBuoc2 "Cây trồng | Vật nuôi"). */
export function Segmented<T extends string>({
  options,
  value,
  onChange,
}: {
  options: readonly { value: T; label: string }[];
  value: T;
  onChange: (v: T) => void;
}) {
  return (
    <View style={s.seg} accessibilityRole="tablist">
      {options.map((o) => {
        const on = o.value === value;
        return (
          <Pressable
            key={o.value}
            accessibilityRole="tab"
            accessibilityState={{ selected: on }}
            onPress={() => onChange(o.value)}
            style={[s.segItem, on && s.segOn]}
          >
            <Text style={[s.segText, on && s.segTextOn]}>{o.label}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

/** Chip chọn nhiều (loại dữ liệu cho xem, G7). */
export function MultiChips<T extends string>({
  options,
  value,
  onToggle,
}: {
  options: readonly { value: T; label: string }[];
  value: readonly T[];
  onToggle: (v: T) => void;
}) {
  return (
    <View style={s.chips}>
      {options.map((o) => {
        const on = value.includes(o.value);
        return (
          <Pressable
            key={o.value}
            accessibilityRole="checkbox"
            accessibilityState={{ checked: on }}
            onPress={() => onToggle(o.value)}
            style={[s.chip, on && s.chipOn]}
          >
            <Text style={[s.chipText, on && s.chipTextOn]}>{o.label}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

/** Ô đánh dấu có nhãn. */
export function Check({
  label,
  sub,
  checked,
  disabled = false,
  onPress,
}: {
  label: string;
  sub?: string | null;
  checked: boolean;
  disabled?: boolean;
  onPress: () => void;
}) {
  return (
    <Pressable
      accessibilityRole="checkbox"
      accessibilityState={{ checked, disabled }}
      disabled={disabled}
      onPress={onPress}
      style={[s.check, disabled && { opacity: 0.5 }]}
    >
      <View style={[s.box, checked && s.boxOn]}>
        {checked ? <Text style={s.tick}>✓</Text> : null}
      </View>
      <View style={{ flex: 1 }}>
        <Text style={s.checkLabel}>{label}</Text>
        {sub ? <Text style={s.muted}>{sub}</Text> : null}
      </View>
    </Pressable>
  );
}

const pad = (n: number) => String(n).padStart(2, '0');

/**
 * Lịch chọn khoảng ngày (KHBuoc1, Lịch gieo trồng): bấm ngày đầu rồi ngày cuối; ngày trong khung chuẩn Admin gạch
 * chân. Ngày dạng yyyy-MM-dd.
 */
export function RangeCalendar({
  from,
  to,
  standard,
  onChange,
}: {
  from: string;
  to: string;
  standard?: { from: string; to: string } | null;
  onChange: (from: string, to: string) => void;
}) {
  const start = from || standard?.from || todayVn();
  const [ym, setYm] = useState(() => ({
    year: Number(start.slice(0, 4)),
    month: Number(start.slice(5, 7)),
  }));
  const weeks = useMemo(() => {
    const first = new Date(Date.UTC(ym.year, ym.month - 1, 1));
    const days = new Date(Date.UTC(ym.year, ym.month, 0)).getUTCDate();
    const cells: (string | null)[] = Array.from(
      { length: (first.getUTCDay() + 6) % 7 },
      () => null,
    );
    for (let d = 1; d <= days; d++) cells.push(`${ym.year}-${pad(ym.month)}-${pad(d)}`);
    while (cells.length % 7 !== 0) cells.push(null);
    const out: (string | null)[][] = [];
    for (let i = 0; i < cells.length; i += 7) out.push(cells.slice(i, i + 7));
    return out;
  }, [ym]);
  const pick = (iso: string) => {
    if (!from || (from && to) || iso < from) onChange(iso, '');
    else onChange(from, iso);
  };
  return (
    <View style={s.cal}>
      <View style={s.calHead}>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={vi.weather.prevMonth}
          onPress={() => setYm(shiftMonth(ym.year, ym.month, -1))}
          style={s.calNav}
        >
          <Text style={s.calNavText}>‹</Text>
        </Pressable>
        <Text style={s.checkLabel}>{vi.weather.month(ym.month, ym.year)}</Text>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={vi.weather.nextMonth}
          onPress={() => setYm(shiftMonth(ym.year, ym.month, 1))}
          style={s.calNav}
        >
          <Text style={s.calNavText}>›</Text>
        </Pressable>
      </View>
      <View style={s.calRow}>
        {vi.weather.weekdays.map((w) => (
          <Text key={w} style={[s.calCell, s.muted]}>
            {w}
          </Text>
        ))}
      </View>
      {weeks.map((w, i) => (
        <View key={i} style={s.calRow}>
          {w.map((iso, j) => {
            if (!iso) return <View key={j} style={s.calCell} />;
            const edge = iso === from || iso === to;
            const inside = from && to && iso > from && iso < to;
            const std = standard && iso >= standard.from && iso <= standard.to;
            return (
              <Pressable
                key={iso}
                accessibilityRole="button"
                onPress={() => pick(iso)}
                style={[s.calCell, inside && s.calIn, edge && s.calEdge]}
              >
                <Text style={[s.calDay, std && s.calStd, edge && { color: color.textOnPrimary }]}>
                  {Number(iso.slice(8))}
                </Text>
              </Pressable>
            );
          })}
        </View>
      ))}
    </View>
  );
}

export const s = StyleSheet.create({
  seg: {
    flexDirection: 'row',
    gap: space[1],
    padding: 3,
    backgroundColor: color.divider,
    borderRadius: radius.md,
  },
  segItem: {
    flex: 1,
    minHeight: size.touchTarget,
    borderRadius: radius.sm,
    alignItems: 'center',
    justifyContent: 'center',
  },
  segOn: {
    backgroundColor: color.surface,
    shadowColor: color.scrimForest,
    shadowOpacity: 0.12,
    shadowRadius: 2,
    shadowOffset: { width: 0, height: 1 },
    elevation: 1,
  },
  segText: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.bold },
  segTextOn: { color: color.text },
  badge: {
    minHeight: 24,
    borderRadius: radius.sm,
    paddingHorizontal: space[2],
    alignSelf: 'flex-start',
    justifyContent: 'center',
  },
  badgeText: { fontSize: fontSize.small, fontFamily: fonts.bold },
  track: {
    height: 8,
    borderRadius: 4,
    backgroundColor: color.divider,
    overflow: 'hidden',
  },
  fill: { height: 8, backgroundColor: color.primary },
  wizard: { flexDirection: 'row', gap: space[2] },
  wizardItem: {
    flex: 1,
    fontSize: fontSize.caption,
    color: color.textMuted,
    fontFamily: fonts.regular,
    borderTopWidth: 3,
    borderTopColor: color.divider,
    paddingTop: space[1],
  },
  wizardActive: { color: color.primary, fontFamily: fonts.bold, borderTopColor: color.primary },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: space[2] },
  chip: {
    minHeight: size.touchTarget,
    paddingHorizontal: 14,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.border,
    backgroundColor: color.surface,
    justifyContent: 'center',
  },
  chipOn: { backgroundColor: color.primary, borderColor: color.primary },
  chipText: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  chipTextOn: { color: color.textOnPrimary },
  check: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    minHeight: size.touchTarget,
    paddingVertical: space[1],
  },
  box: {
    width: 24,
    height: 24,
    borderRadius: radius.sm,
    borderWidth: 2,
    borderColor: color.border,
    alignItems: 'center',
    justifyContent: 'center',
  },
  boxOn: { backgroundColor: color.primary, borderColor: color.primary },
  tick: { color: color.textOnPrimary, fontFamily: fonts.bold, fontSize: fontSize.small },
  checkLabel: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  muted: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  strong: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  item: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    shadowColor: color.scrimForest,
    shadowOpacity: 0.1,
    shadowRadius: 3,
    shadowOffset: { width: 0, height: 1 },
    elevation: 1,
    padding: space[3],
    gap: space[1],
    minHeight: size.touchTarget + 16,
  },
  itemOn: { borderWidth: 2, borderColor: color.primary },
  row: { flexDirection: 'row', alignItems: 'center', gap: space[2] },
  cal: { backgroundColor: color.surface, borderRadius: radius.lg, padding: space[2] },
  calHead: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' },
  calNav: {
    width: size.touchTarget,
    height: size.touchTarget,
    alignItems: 'center',
    justifyContent: 'center',
  },
  calNavText: { fontSize: fontSize.title, color: color.primary, fontFamily: fonts.bold },
  calRow: { flexDirection: 'row' },
  calCell: {
    flex: 1,
    height: size.touchTarget,
    alignItems: 'center',
    justifyContent: 'center',
    textAlign: 'center',
    textAlignVertical: 'center',
  },
  calIn: { backgroundColor: color.primarySoft },
  calEdge: { backgroundColor: color.primary, borderRadius: radius.md },
  calDay: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.regular },
  calStd: { textDecorationLine: 'underline', fontFamily: fonts.bold },
});
