import { router } from 'expo-router';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import type { MachineUse, PlanSummary } from '@htx/api-client';
import { formatDateTime, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Icon } from '@/components/icons';
import { Badge } from '@/components/production';
import { Card, fonts } from '@/components/ui';
import { useMineFields, useReviewItem, useReviewItems } from '@/hooks/useReview';
import { mineAction, mineReason, reviewChange, type CompareRow, type Fields } from '@/logic/review';

/** Dải ở trang chủ mở màn "Cần xem lại". Không có mục nào thì không hiện. */
export function ReviewBanner() {
  const n = useReviewItems().data?.length ?? 0;
  if (n === 0) return null;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLiveRegion="polite"
      onPress={() => router.push('/CanXemLai')}
      style={({ pressed }) => [st.banner, pressed && st.pressed]}
    >
      <Icon name="warning" size={22} color={color.warning} />
      <View style={st.grow}>
        <Text style={st.bannerTitle}>{vi.review.banner(n)}</Text>
        <Text style={st.text}>{vi.review.bannerHint}</Text>
      </View>
      <Icon name="chevron" size={20} strokeWidth={2} color={color.textMuted} />
    </Pressable>
  );
}

/** Hai bản cạnh nhau; ô khác nhau có nền màu và nhãn "Khác". */
export function CompareTable({ rows }: { rows: readonly CompareRow[] }) {
  return (
    <Card style={st.table}>
      <View style={st.row}>
        <Text style={[st.head, st.grow]}>{vi.review.mine}</Text>
        <Text style={[st.head, st.grow]}>{vi.review.server}</Text>
      </View>
      {rows.map((r) => (
        <View
          key={r.label}
          accessible
          accessibilityLabel={vi.review.rowLabel(r.label, r.mine, r.server, r.differs)}
          style={[st.cell, r.differs && st.differs]}
        >
          <View style={st.labelRow}>
            <Text style={st.label}>{r.label}</Text>
            {r.differs ? <Badge text={vi.review.differs} tone="warn" /> : null}
          </View>
          <View style={st.row}>
            <Text style={[st.value, st.grow]}>{r.mine}</Text>
            <Text style={[st.value, st.grow]}>{r.server}</Text>
          </View>
        </View>
      ))}
    </Card>
  );
}

/** Một bản, khi không có bản kia để so. */
export function FieldList({ title, fields }: { title: string; fields: Fields }) {
  return (
    <Card style={st.table}>
      <Text style={st.head}>{title}</Text>
      {fields.map(([label, value]) => (
        <View key={label} style={st.cell}>
          <Text style={st.label}>{label}</Text>
          <Text style={st.value}>{value}</Text>
        </View>
      ))}
    </Card>
  );
}

/** Trên form sửa lại từ bản máy chủ: phần người dùng đã nhập trước đó, để đối chiếu. */
export function ReviewMine({
  reviewId,
  plan,
  machines,
}: {
  reviewId: string | undefined;
  plan?: PlanSummary;
  machines?: readonly MachineUse[];
}) {
  const { item } = useReviewItem(reviewId);
  const fields = useMineFields(item, { plan, machines });
  const change = item ? reviewChange(item) : null;
  if (!item || !change) return null;
  const action = mineAction(change);
  const reason = mineReason(item);
  return (
    <View style={st.mine}>
      <Text style={st.bannerTitle}>{vi.review.formTitle}</Text>
      <Text style={st.text}>{vi.review.enteredAt(formatDateTime(item.createdAt))}</Text>
      {action ? <Text style={st.value}>{vi.review.myAction(action)}</Text> : null}
      {[...fields, ...(reason ? [[vi.diary.reason, reason] as const] : [])].map(
        ([label, value]) => (
          <View key={label}>
            <Text style={st.label}>{label}</Text>
            <Text style={st.value}>{value}</Text>
          </View>
        ),
      )}
      <Text style={st.text}>{vi.review.formHint}</Text>
    </View>
  );
}

const st = StyleSheet.create({
  banner: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    minHeight: size.touchTarget,
    padding: space[3],
    borderRadius: radius.md,
    backgroundColor: color.warningSoft,
  },
  pressed: { opacity: 0.8 },
  bannerTitle: { fontSize: fontSize.body, color: color.warning, fontFamily: fonts.bold },
  text: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.regular },
  grow: { flex: 1 },
  table: { gap: space[2] },
  row: { flexDirection: 'row', gap: space[3] },
  head: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  cell: { padding: space[2], gap: space[1], borderRadius: radius.md },
  differs: { backgroundColor: color.warningSoft },
  labelRow: { flexDirection: 'row', alignItems: 'center', gap: space[2] },
  label: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  value: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.regular },
  mine: {
    padding: space[3],
    gap: space[2],
    borderRadius: radius.md,
    backgroundColor: color.warningSoft,
  },
});
