import type { ReactNode } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from './Button';
import { Icon, type IconName } from './icons';
import { Badge } from './production';
import { Card, cardShadow, fonts, GhostButton } from './ui';

/**
 * Mảnh giao diện dùng chung của các màn danh sách và form theo thiết kế (admin.css): ô tìm (.srch), hàng chip lọc
 * (.fil, .tabs), dòng danh sách (.lr), nhãn/lỗi trường (.lbl, .em), ô chọn (.inp), ô số (.pnl), vùng hủy (.dz),
 * dải xám (.strip.gr), chân "Hủy" + lưu.
 */

type Tone = 'ok' | 'info' | 'warn' | 'danger' | 'neutral';

/** Ô tìm (.srch): 48px, viền 1.5, kính lúp bên trái. */
export function SearchBox({
  value,
  onChangeText,
  placeholder,
}: {
  value: string;
  onChangeText: (v: string) => void;
  placeholder: string;
}) {
  return (
    <View style={st.search}>
      <Icon name="search" size={20} strokeWidth={2} color={color.textDisabled} />
      <TextInput
        value={value}
        onChangeText={onChangeText}
        placeholder={placeholder}
        placeholderTextColor={color.textDisabled}
        accessibilityLabel={placeholder}
        autoCorrect={false}
        style={st.searchInput}
      />
    </View>
  );
}

/** Hàng chip lọc cuộn ngang (.fil); `strip` = dải trắng có viền dưới ngay dưới thanh trên (.tabs). */
export function FilterChips<T extends string>({
  options,
  value,
  onChange,
  strip = false,
}: {
  options: readonly { value: T; label: string }[];
  value: T | null;
  onChange: (v: T) => void;
  strip?: boolean;
}) {
  return (
    <View style={strip ? st.strip : null}>
      <ScrollView
        horizontal
        showsHorizontalScrollIndicator={false}
        style={st.filWrap}
        contentContainerStyle={[st.fil, strip && st.stripChips]}
      >
        {options.map((o) => {
          const on = o.value === value;
          return (
            <Pressable
              key={o.value}
              accessibilityRole={strip ? 'tab' : 'radio'}
              accessibilityState={{ selected: on }}
              onPress={() => onChange(o.value)}
              style={[st.chip, on && st.chipOn]}
            >
              <Text style={[st.chipText, on && st.chipTextOn]}>{o.label}</Text>
            </Pressable>
          );
        })}
      </ScrollView>
    </View>
  );
}

/** Thẻ chứa các dòng danh sách, dòng cách nhau bằng vạch 1px. */
export function ListCard({ children }: { children: ReactNode }) {
  return <Card style={st.listCard}>{children}</Card>;
}

/**
 * Dòng danh sách (.lr): icon tùy chọn, tiêu đề 16 đậm, dòng phụ 13 xám, phần thêm dưới tiêu đề, phần phải
 * (nhãn, số tiền) hoặc huy hiệu, mũi tên xám khi bấm được.
 */
export function ListRow({
  title,
  sub,
  extra,
  right,
  badge,
  icon,
  first = false,
  disabled = false,
  onPress,
  chevron,
}: {
  title: string;
  sub?: string | null | undefined;
  extra?: ReactNode;
  right?: ReactNode;
  badge?: { text: string; tone: Tone } | null | undefined;
  icon?: IconName | undefined;
  first?: boolean;
  disabled?: boolean;
  onPress?: (() => void) | undefined;
  /** Mặc định hiện khi dòng bấm được. */
  chevron?: boolean;
}) {
  const pressable = Boolean(onPress) && !disabled;
  const showChevron = chevron ?? pressable;
  return (
    <Pressable
      accessibilityRole={onPress ? 'button' : undefined}
      accessibilityState={onPress ? { disabled } : undefined}
      disabled={!pressable}
      onPress={onPress}
      style={({ pressed }) => [st.row, !first && st.rowLine, pressed && st.rowPressed]}
    >
      {icon ? (
        <View style={st.rowIcon}>
          <Icon name={icon} size={22} color={color.primary} />
        </View>
      ) : null}
      <View style={st.rowText}>
        <Text style={st.rowTitle} numberOfLines={2}>
          {title}
        </Text>
        {sub ? <Text style={st.rowSub}>{sub}</Text> : null}
        {extra}
      </View>
      {right}
      {badge ? <Badge text={badge.text} tone={badge.tone} /> : null}
      {showChevron ? (
        <Icon name="chevron" size={20} strokeWidth={2} color={color.textMuted} />
      ) : null}
    </Pressable>
  );
}

/** Nhãn trường form (.lbl) có dấu * đỏ khi bắt buộc. */
export function FieldLabel({ text, required = false }: { text: string; required?: boolean }) {
  return (
    <Text style={st.label}>
      {text}
      {required ? <Text style={st.star}> *</Text> : null}
    </Text>
  );
}

/** Dòng lỗi dưới trường (.em): biểu tượng cảnh báo + chữ đỏ. */
export function FieldError({ text }: { text?: string | undefined }) {
  if (!text) return null;
  return (
    <View accessibilityRole="alert" style={st.errRow}>
      <Icon name="alert" size={16} strokeWidth={2.2} color={color.danger} />
      <Text style={st.err}>{text}</Text>
    </View>
  );
}

/** Nhãn + nội dung tùy ý (nhóm chip, ô nhập kèm đơn vị) + dòng lỗi hoặc gợi ý. */
export function Field({
  label,
  required = false,
  error,
  hint,
  children,
}: {
  label: string;
  required?: boolean;
  error?: string | undefined;
  hint?: string | undefined;
  children: ReactNode;
}) {
  return (
    <View style={st.field}>
      <FieldLabel text={label} required={required} />
      {children}
      {error ? <FieldError text={error} /> : hint ? <Text style={st.hint}>{hint}</Text> : null}
    </View>
  );
}

/**
 * Ô kiểu ô nhập (.inp): bấm để chọn (ngày, mục) hoặc chỉ đọc (kho) khi không có `onPress`. Giá trị rỗng hiện gợi ý
 * xám. `error` là chuỗi thì hiện dòng lỗi dưới ô, là `true` thì chỉ tô viền đỏ.
 */
export function FieldBox({
  label,
  value,
  placeholder = vi.admin.choose,
  required = false,
  error,
  icon = 'calendar',
  onPress,
}: {
  label: string;
  value: string | null;
  placeholder?: string;
  required?: boolean;
  error?: string | boolean | undefined;
  icon?: IconName | null;
  onPress?: () => void;
}) {
  const body = (
    <>
      <Text style={[st.boxValue, !value && st.boxPlaceholder]} numberOfLines={1}>
        {value || placeholder}
      </Text>
      {icon ? <Icon name={icon} size={20} color={color.textMuted} /> : null}
    </>
  );
  return (
    <View style={st.field}>
      <FieldLabel text={label} required={required} />
      {onPress ? (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={label}
          onPress={onPress}
          style={[st.box, error ? st.boxBad : null]}
        >
          {body}
        </Pressable>
      ) : (
        <View style={[st.box, st.boxRead]}>{body}</View>
      )}
      {typeof error === 'string' ? <FieldError text={error} /> : null}
    </View>
  );
}

/** Đơn vị bên phải ô nhập ("ha", "tấn", "cuộn"). */
export function Unit({ text }: { text: string }) {
  return <Text style={st.unit}>{text}</Text>;
}

/** Dòng ghi chú xám (lần sửa cuối, ghi chú phụ). */
export function MutedNote({ text }: { text: string }) {
  return <Text style={st.muted}>{text}</Text>;
}

/** Ô số (.pnl) chia cột: nhãn nhỏ xám, số 20 đậm. */
export function KpiPanel({ items }: { items: [string, string][] }) {
  return (
    <View style={st.kpi}>
      {items.map(([k, v], i) => (
        <View key={k} style={[st.kpiCell, i > 0 && st.kpiLine]}>
          <Text style={st.note}>{k}</Text>
          <Text style={st.bigValue}>{v}</Text>
        </View>
      ))}
    </View>
  );
}

/** Ô tổng (.pnl ngang): nhãn bên trái, số lớn bên phải. */
export function TotalPanel({ label, value }: { label: string; value: string }) {
  return (
    <View style={st.total}>
      <Text style={[st.note, st.grow]}>{label}</Text>
      <Text style={st.bigValue}>{value}</Text>
    </View>
  );
}

/** Vùng hủy (.dz): lời nhắc xám bên trái, nút viền đỏ bên phải. */
export function DangerZone({
  note,
  title,
  onPress,
}: {
  note: string;
  title: string;
  onPress: () => void;
}) {
  return (
    <View style={st.dz}>
      <Text style={st.dzNote}>{note}</Text>
      <Pressable
        accessibilityRole="button"
        onPress={onPress}
        style={({ pressed }) => [st.dzBtn, pressed && st.dzBtnPressed]}
      >
        <Text style={st.dzText}>{title}</Text>
      </Pressable>
    </View>
  );
}

/** Dải ghi chú xám (.strip.gr): nền trắng, chữ xám, như dòng "lần sửa trước". */
export function GreyStrip({ text }: { text: string }) {
  return (
    <View style={st.grey}>
      <Text style={st.greyText}>{text}</Text>
    </View>
  );
}

/** Nút viền đứt (.ac dashed): "+ Thêm vật tư". */
export function DashedButton({ title, onPress }: { title: string; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={({ pressed }) => [st.dashed, pressed && st.softPressed]}
    >
      <Text style={st.dashedText}>{title}</Text>
    </Pressable>
  );
}

/** Nút chụp ảnh hóa đơn: viền đứt xanh, nền xanh rất nhạt, icon máy ảnh. */
export function PhotoButton({ title, onPress }: { title: string; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={({ pressed }) => [st.photo, pressed && st.softPressed]}
    >
      <Icon name="camera" size={22} color={color.primary} />
      <Text style={st.dashedText}>{title}</Text>
    </Pressable>
  );
}

/** Thẻ form (.card.form): các ô cách nhau 12. */
export function FormCard({ children }: { children: ReactNode }) {
  return <Card style={st.form}>{children}</Card>;
}

/** Chân form tạo mới: "Hủy" (96px) + nút lưu. */
export function CancelSaveFooter({
  onCancel,
  title,
  onPress,
  loading = false,
  disabled = false,
}: {
  onCancel: () => void;
  title: string;
  onPress: () => void;
  loading?: boolean;
  disabled?: boolean;
}) {
  return (
    <View style={st.foot}>
      <View style={st.cancel}>
        <GhostButton title={vi.common.cancel} onPress={onCancel} />
      </View>
      <View style={st.grow}>
        <Button title={title} onPress={onPress} loading={loading} disabled={disabled} />
      </View>
    </View>
  );
}

const panel = {
  backgroundColor: color.surface,
  borderRadius: radius.lg,
  ...cardShadow,
} as const;

const st = StyleSheet.create({
  grow: { flex: 1 },
  search: {
    minHeight: 48,
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[2],
    paddingHorizontal: 14,
    borderWidth: 1.5,
    borderColor: color.border,
    borderRadius: radius.md,
    backgroundColor: color.surface,
  },
  searchInput: {
    flex: 1,
    minHeight: 46,
    fontSize: 15,
    color: color.text,
    fontFamily: fonts.regular,
  },
  strip: {
    backgroundColor: color.surface,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
  stripChips: { paddingHorizontal: space[4], paddingVertical: 10 },
  filWrap: { flexGrow: 0 },
  fil: { flexDirection: 'row', gap: space[2] },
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
  listCard: { gap: 0, paddingVertical: space[1] },
  row: {
    minHeight: 64,
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    paddingVertical: 10,
  },
  rowLine: { borderTopWidth: 1, borderTopColor: color.divider },
  rowPressed: { opacity: 0.7 },
  rowIcon: {
    width: 40,
    height: 40,
    borderRadius: radius.md,
    backgroundColor: color.primarySoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  rowText: { flex: 1, minWidth: 0, gap: 2 },
  rowTitle: { fontSize: fontSize.body, lineHeight: 21, color: color.text, fontFamily: fonts.bold },
  rowSub: {
    fontSize: fontSize.caption,
    lineHeight: 18,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  field: { gap: 6 },
  label: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  star: { color: color.danger },
  errRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 6 },
  err: { flex: 1, fontSize: fontSize.small, color: color.danger, fontFamily: fonts.bold },
  hint: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  box: {
    minHeight: size.inputHeight,
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[2],
    paddingHorizontal: 14,
    borderWidth: 1.5,
    borderColor: color.border,
    borderRadius: radius.md,
    backgroundColor: color.surface,
  },
  boxBad: { borderColor: color.danger, backgroundColor: color.dangerSoft },
  boxRead: { backgroundColor: color.surfaceAlt },
  boxValue: { flex: 1, fontSize: fontSize.body, color: color.text, fontFamily: fonts.regular },
  boxPlaceholder: { color: color.textDisabled },
  unit: {
    fontSize: fontSize.body,
    color: color.textMuted,
    fontFamily: fonts.regular,
    marginHorizontal: space[2],
  },
  muted: {
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  note: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  kpi: { flexDirection: 'row', ...panel },
  kpiCell: { flex: 1, paddingHorizontal: 14, paddingVertical: 10, gap: 2 },
  kpiLine: { borderLeftWidth: 1, borderLeftColor: color.divider },
  bigValue: { fontSize: 20, color: color.text, fontFamily: fonts.heavy },
  total: {
    flexDirection: 'row',
    alignItems: 'baseline',
    gap: space[3],
    paddingHorizontal: 14,
    paddingVertical: space[3],
    ...panel,
  },
  dz: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    paddingHorizontal: 14,
    paddingVertical: space[3],
    ...panel,
  },
  dzNote: {
    flex: 1,
    fontSize: fontSize.caption,
    lineHeight: 18,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  dzBtn: {
    minHeight: size.touchTarget,
    paddingHorizontal: 14,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.dangerBorder,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
  },
  dzBtnPressed: { backgroundColor: color.dangerSoft },
  dzText: { fontSize: fontSize.small, color: color.danger, fontFamily: fonts.bold },
  grey: {
    backgroundColor: color.surface,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: color.divider,
    paddingHorizontal: space[4],
    paddingVertical: 10,
  },
  greyText: {
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  dashed: {
    minHeight: 48,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderStyle: 'dashed',
    borderColor: color.primaryBorder,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: space[4],
  },
  photo: {
    minHeight: 56,
    flexDirection: 'row',
    gap: space[2],
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderStyle: 'dashed',
    borderColor: color.primaryBorder,
    backgroundColor: color.rowHighlight,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: space[4],
  },
  softPressed: { backgroundColor: color.primarySoft },
  dashedText: { fontSize: fontSize.body, color: color.primary, fontFamily: fonts.bold },
  form: { gap: space[3] },
  foot: { flexDirection: 'row', gap: space[3] },
  cancel: { width: 96 },
});
