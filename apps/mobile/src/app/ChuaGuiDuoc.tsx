import { router } from 'expo-router';
import { Alert, StyleSheet, Text, View } from 'react-native';
import { formatDateTime, vi } from '@htx/shared';
import { color, fontSize, space } from '@htx/ui-tokens';
import {
  AppBar,
  Card,
  Empty,
  ErrorBanner,
  GhostButton,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  Strip,
  fonts,
} from '@/components/ui';
import { useRedoTargets } from '@/hooks/useFailed';
import { useDiscardFailed, useOutboxFailed, useRetryFailed } from '@/hooks/useOutbox';
import type { OutboxItem } from '@/lib/outbox';
import { loginErrorText } from '@/logic/auth';
import { failedOpenTarget, failedTitle, type RedoTarget } from '@/logic/failedOps';

/** Từng thao tác máy chủ từ chối: lý do, mở lại form để sửa, gửi lại hoặc bỏ. */
export default function ChuaGuiDuoc() {
  const q = useOutboxFailed();
  const items = q.data ?? [];
  const targets = useRedoTargets(items);
  const retry = useRetryFailed();
  const discard = useDiscardFailed();
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError error={q.error} onRetry={() => void q.refetch()} />;
  const error = retry.error ?? discard.error;
  const busy = retry.isPending || discard.isPending;
  return (
    <Screen bar={<AppBar title={vi.failedOps.title} />}>
      {error ? <ErrorBanner text={loginErrorText(error)} /> : null}
      {items.length === 0 ? (
        <Empty text={vi.failedOps.empty} />
      ) : (
        <Strip text={vi.failedOps.hint} />
      )}
      {items.map((item) => (
        <FailedCard
          key={item.id}
          item={item}
          target={targets.get(item.id)}
          busy={busy}
          onRetry={() => retry.mutate(item.id)}
          onDiscard={() => discard.mutate(item.id)}
        />
      ))}
    </Screen>
  );
}

function FailedCard({
  item,
  target,
  busy,
  onRetry,
  onDiscard,
}: {
  item: OutboxItem;
  target: RedoTarget | undefined;
  busy: boolean;
  onRetry: () => void;
  onDiscard: () => void;
}) {
  const open = target ? null : failedOpenTarget(item);
  const askDiscard = () =>
    Alert.alert(vi.failedOps.discardTitle, vi.outbox.discardBody, [
      { text: vi.common.cancel, style: 'cancel' },
      { text: vi.outbox.discard, style: 'destructive', onPress: onDiscard },
    ]);
  return (
    <Card>
      <Text style={st.title}>{failedTitle(item)}</Text>
      <Text style={st.muted}>{vi.review.enteredAt(formatDateTime(item.createdAt))}</Text>
      {item.lastError ? <Text style={st.reason}>{vi.failedOps.reason(item.lastError)}</Text> : null}
      <View style={st.actions}>
        {target ? (
          <View style={st.grow}>
            <GhostButton small title={vi.failedOps.edit} onPress={() => router.push(target)} />
          </View>
        ) : null}
        {open ? (
          <View style={st.grow}>
            <GhostButton small title={vi.failedOps.open} onPress={() => router.push(open)} />
          </View>
        ) : null}
        <View style={st.grow}>
          <GhostButton small title={vi.outbox.retry} onPress={() => !busy && onRetry()} />
        </View>
        <LinkButton danger title={vi.outbox.discard} onPress={() => !busy && askDiscard()} />
      </View>
    </Card>
  );
}

const st = StyleSheet.create({
  title: { color: color.text, fontSize: fontSize.body, fontFamily: fonts.bold },
  muted: { color: color.textMuted, fontSize: fontSize.small, fontFamily: fonts.regular },
  reason: { color: color.danger, fontSize: fontSize.small, fontFamily: fonts.bold },
  actions: { flexDirection: 'row', alignItems: 'center', gap: space[3] },
  grow: { flex: 1 },
});
