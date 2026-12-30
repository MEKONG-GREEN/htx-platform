import { router } from 'expo-router';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Badge } from '@/components/production';
import { fonts } from '@/components/ui';
import { useWaitingCount } from '@/hooks/usePending';
import type { Waiting } from '@/logic/pending';

/** Nhãn của bản ghi đang nằm trên máy: "Chờ gửi" hoặc "Chưa gửi được"; máy chủ đã nhận thì không hiện gì. Bấm nhãn lỗi để xem lý do, sửa. */
export function WaitingBadge({ waiting }: { waiting: Waiting | undefined }) {
  if (!waiting || waiting.state === 'sent') return null;
  return waiting.state === 'failed' ? (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${vi.offline.rejected}. ${vi.failedOps.review}`}
      hitSlop={space[3]}
      onPress={() => router.push('/ChuaGuiDuoc')}
    >
      <Badge text={`${vi.offline.rejected} ›`} tone="danger" />
    </Pressable>
  ) : (
    <Badge text={vi.offline.waiting} tone="info" />
  );
}

/** Dải ở trang chủ: số thao tác và ảnh đang chờ gửi. Không có gì chờ thì không hiện. */
export function OutboxWaiting() {
  const count = useWaitingCount().data;
  if (!count || count.ops + count.photos === 0) return null;
  const parts = [
    ...(count.ops > 0 ? [vi.offline.waitingOps(count.ops)] : []),
    ...(count.photos > 0 ? [vi.offline.waitingPhotos(count.photos)] : []),
  ];
  return (
    <View style={st.box} accessibilityLiveRegion="polite">
      <Text style={st.title}>{vi.offline.waitingAll(parts.join(', '))}</Text>
      <Text style={st.hint}>{vi.offline.waitingHint}</Text>
    </View>
  );
}

const st = StyleSheet.create({
  box: {
    backgroundColor: color.secondarySoft,
    borderRadius: radius.md,
    padding: space[3],
    gap: space[1],
  },
  title: { color: color.secondary, fontSize: fontSize.body, fontFamily: fonts.bold },
  hint: { color: color.text, fontSize: fontSize.small, fontFamily: fonts.regular },
});
