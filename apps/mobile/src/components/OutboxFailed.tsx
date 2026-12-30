import { router } from 'expo-router';
import { Alert, StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { GhostButton, LinkButton, fonts } from '@/components/ui';
import { failedTitle } from '@/logic/failedOps';
import { useDiscardFailed, useOutboxFailed, useRetryFailed } from '@/hooks/useOutbox';

/**
 * Báo thao tác ghi không lưu được lên máy chủ (hàng đợi src/lib/outbox.ts): người dùng đã thấy "đã lưu trên máy" nên
 * phải biết khi gửi hỏng, rồi chọn gửi lại hoặc bỏ. Không có mục lỗi thì không hiện gì.
 */
export function OutboxFailed() {
  const q = useOutboxFailed();
  const retry = useRetryFailed();
  const discard = useDiscardFailed();
  const items = q.data ?? [];
  if (items.length === 0) return null;
  const last = items[items.length - 1];
  const busy = retry.isPending || discard.isPending;
  const askDiscard = () =>
    Alert.alert(vi.outbox.discardTitle, vi.outbox.discardBody, [
      { text: vi.common.cancel, style: 'cancel' },
      { text: vi.outbox.discard, style: 'destructive', onPress: () => discard.mutate(undefined) },
    ]);
  return (
    <View style={styles.box} accessibilityLiveRegion="polite">
      <Text style={styles.title}>{vi.outbox.failed(items.length)}</Text>
      {last?.lastError ? (
        <Text
          style={styles.detail}
        >{`${failedTitle(last)}. ${vi.failedOps.reason(last.lastError)}`}</Text>
      ) : null}
      <GhostButton small title={vi.failedOps.review} onPress={() => router.push('/ChuaGuiDuoc')} />
      <View style={styles.actions}>
        <View style={styles.half}>
          <GhostButton
            small
            title={vi.outbox.retry}
            onPress={() => !busy && retry.mutate(undefined)}
          />
        </View>
        <LinkButton danger title={vi.outbox.discard} onPress={() => !busy && askDiscard()} />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  box: {
    backgroundColor: color.dangerSoft,
    borderColor: color.dangerBorder,
    borderWidth: 1,
    borderRadius: radius.md,
    padding: space[3],
    gap: space[2],
  },
  title: { color: color.danger, fontSize: fontSize.body, fontFamily: fonts.bold },
  detail: { color: color.text, fontSize: fontSize.small, fontFamily: fonts.regular },
  actions: { flexDirection: 'row', alignItems: 'center', gap: space[3] },
  half: { flex: 1 },
});
