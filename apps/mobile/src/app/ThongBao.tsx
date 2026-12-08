import { router } from 'expo-router';
import { useState } from 'react';
import { FlatList, Pressable, StyleSheet, Text, View } from 'react-native';
import type { Notification, NotificationType } from '@htx/api-client';
import { formatDateTime, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { AppBar, Empty, fonts, LoadError, Loading, Screen } from '@/components/ui';
import { useMarkRead, useNotifications } from '@/hooks/usePlatform';
import { groupByDay } from '@/logic/notifications';

// Màu, ký hiệu theo loại (artboard ThongBao).
const kind: Record<NotificationType, { bg: string; fg: string; icon: string }> = {
  task_due: { bg: color.secondarySoft, fg: color.secondary, icon: '◷' },
  task_overdue: { bg: color.dangerSoft, fg: color.danger, icon: '!' },
  crop_calendar: { bg: color.primarySoft, fg: color.primary, icon: '▦' },
  process_version: { bg: color.primarySoft, fg: color.primary, icon: '≡' },
  admin_review: { bg: color.neutralSoft, fg: color.textMuted, icon: '•' },
  link_result: { bg: color.neutralSoft, fg: color.textMuted, icon: '⇄' },
  service_charge: { bg: color.secondarySoft, fg: color.secondary, icon: '₫' },
  contract_pending: { bg: color.dangerSoft, fg: color.danger, icon: '✎' },
  contract_signed: { bg: color.primarySoft, fg: color.primary, icon: '✓' },
  collection_appointment: { bg: color.secondarySoft, fg: color.secondary, icon: '◷' },
  weigh_review: { bg: color.dangerSoft, fg: color.danger, icon: '⚖' },
  task_assigned: { bg: color.secondarySoft, fg: color.secondary, icon: '☐' },
  task_submitted: { bg: color.secondarySoft, fg: color.secondary, icon: '↑' },
  task_reviewed: { bg: color.primarySoft, fg: color.primary, icon: '✓' },
  task_cancelled: { bg: color.neutralSoft, fg: color.textMuted, icon: '×' },
  link_request: { bg: color.secondarySoft, fg: color.secondary, icon: '⇄' },
};

/** Artboard ThongBao (FN-28 luồng phụ): Tất cả / Chưa đọc, "Đọc tất cả", bấm mở đúng màn. */
export default function ThongBao() {
  const [unreadOnly, setUnreadOnly] = useState(false);
  const list = useNotifications(unreadOnly);
  const read = useMarkRead();
  const unread = list.data?.unreadCount ?? 0;

  const open = (n: Notification) => {
    if (!n.readAt) read.mutate({ ids: [n.id] });
    if (n.link) router.push(n.link as never);
  };

  return (
    <Screen
      scroll={false}
      bar={
        <AppBar
          title={vi.notifications.title}
          right={
            <Pressable
              accessibilityRole="button"
              onPress={() => read.mutate({ all: true })}
              style={styles.readAll}
              disabled={unread === 0}
            >
              <Text style={[styles.readAllText, unread === 0 && { color: color.textDisabled }]}>
                {vi.notifications.readAll}
              </Text>
            </Pressable>
          }
        />
      }
    >
      <View style={styles.chips}>
        <Chip label={vi.notifications.all} on={!unreadOnly} onPress={() => setUnreadOnly(false)} />
        <Chip
          label={vi.notifications.unread(unread)}
          on={unreadOnly}
          onPress={() => setUnreadOnly(true)}
        />
      </View>
      {list.isPending ? (
        <Loading />
      ) : list.isError ? (
        <LoadError onRetry={() => void list.refetch()} />
      ) : (
        <FlatList
          data={groupByDay(list.data.items, new Date())}
          keyExtractor={(g) => g.label}
          ListEmptyComponent={<Empty text={vi.notifications.empty} />}
          contentContainerStyle={{ gap: space[3], paddingBottom: space[6] }}
          renderItem={({ item: g }) => (
            <View style={{ gap: space[2] }}>
              <Text style={styles.day}>{g.label}</Text>
              {g.items.map((n) => {
                const k = kind[n.type];
                return (
                  <Pressable
                    key={n.id}
                    accessibilityRole="button"
                    onPress={() => open(n)}
                    style={[styles.item, !n.readAt && { backgroundColor: color.rowHighlight }]}
                  >
                    <View style={[styles.icon, { backgroundColor: k.bg }]}>
                      <Text style={[styles.iconText, { color: k.fg }]}>{k.icon}</Text>
                    </View>
                    <View style={{ flex: 1, gap: 2 }}>
                      <Text style={styles.title}>{n.title}</Text>
                      {n.body ? <Text style={styles.body}>{n.body}</Text> : null}
                      <Text style={styles.time}>{formatDateTime(n.createdAt).slice(0, 5)}</Text>
                    </View>
                    {!n.readAt ? <View style={styles.dot} /> : null}
                  </Pressable>
                );
              })}
            </View>
          )}
        />
      )}
    </Screen>
  );
}

function Chip({ label, on, onPress }: { label: string; on: boolean; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="tab"
      accessibilityState={{ selected: on }}
      onPress={onPress}
      style={[styles.chip, on && { backgroundColor: color.primary, borderColor: color.primary }]}
    >
      <Text style={[styles.chipText, on && { color: color.textOnPrimary }]}>{label}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  readAll: { minHeight: size.touchTarget, justifyContent: 'center', paddingHorizontal: space[2] },
  readAllText: { color: color.primary, fontSize: fontSize.small, fontFamily: fonts.bold },
  chips: { flexDirection: 'row', gap: space[2] },
  chip: {
    minHeight: 36,
    justifyContent: 'center',
    paddingHorizontal: space[3],
    borderRadius: radius.pill,
    borderWidth: 1,
    borderColor: color.border,
    backgroundColor: color.surface,
  },
  chipText: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  day: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.bold },
  item: {
    flexDirection: 'row',
    gap: space[3],
    alignItems: 'flex-start',
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    padding: space[3],
  },
  icon: {
    width: 40,
    height: 40,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
  },
  iconText: { fontSize: fontSize.body, fontFamily: fonts.bold },
  title: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  body: { fontSize: fontSize.small, color: color.textSecondary, fontFamily: fonts.regular },
  time: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  dot: {
    width: 8,
    height: 8,
    borderRadius: radius.pill,
    backgroundColor: color.primary,
    marginTop: 6,
  },
});
