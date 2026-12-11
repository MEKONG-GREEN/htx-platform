import { router } from 'expo-router';
import { useState } from 'react';
import { FlatList, Pressable, StyleSheet, Text, View } from 'react-native';
import type { Notification, NotificationType } from '@htx/api-client';
import { formatDateTime, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Icon, type IconName } from '@/components/icons';
import { AppBar, Empty, fonts, LoadError, Loading, Screen } from '@/components/ui';
import { useMarkRead, useNotifications } from '@/hooks/usePlatform';
import { groupByDay } from '@/logic/notifications';

// Màu, icon theo loại (artboard ThongBao).
const kind: Record<NotificationType, { bg: string; fg: string; icon: IconName }> = {
  task_due: { bg: color.secondarySoft, fg: color.secondary, icon: 'clock' },
  task_overdue: { bg: color.dangerSoft, fg: color.danger, icon: 'warning' },
  crop_calendar: { bg: color.primarySoft, fg: color.primary, icon: 'calendar' },
  process_version: { bg: color.primarySoft, fg: color.primary, icon: 'doc' },
  admin_review: { bg: color.neutralSoft, fg: color.textMuted, icon: 'bell' },
  link_result: { bg: color.neutralSoft, fg: color.textMuted, icon: 'link' },
  service_charge: { bg: color.secondarySoft, fg: color.secondary, icon: 'wrench' },
  contract_pending: { bg: color.dangerSoft, fg: color.danger, icon: 'edit' },
  contract_signed: { bg: color.primarySoft, fg: color.primary, icon: 'check' },
  collection_appointment: { bg: color.secondarySoft, fg: color.secondary, icon: 'clock' },
  weigh_review: { bg: color.dangerSoft, fg: color.danger, icon: 'warning' },
  task_assigned: { bg: color.secondarySoft, fg: color.secondary, icon: 'clipboard' },
  task_submitted: { bg: color.secondarySoft, fg: color.secondary, icon: 'clipboard' },
  task_reviewed: { bg: color.primarySoft, fg: color.primary, icon: 'check' },
  task_cancelled: { bg: color.neutralSoft, fg: color.textMuted, icon: 'clipboard' },
  link_request: { bg: color.secondarySoft, fg: color.secondary, icon: 'link' },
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
        <View style={styles.head}>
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
          <View style={styles.chips} accessibilityRole="tablist">
            <Chip
              label={vi.notifications.all}
              on={!unreadOnly}
              onPress={() => setUnreadOnly(false)}
            />
            <Chip
              label={vi.notifications.unread(unread)}
              on={unreadOnly}
              onPress={() => setUnreadOnly(true)}
            />
          </View>
        </View>
      }
    >
      {list.isPending ? (
        <Loading />
      ) : list.isError ? (
        <LoadError onRetry={() => void list.refetch()} />
      ) : (
        <FlatList
          data={groupByDay(list.data.items, new Date())}
          keyExtractor={(g) => g.label}
          ListEmptyComponent={<Empty text={vi.notifications.empty} />}
          contentContainerStyle={styles.listBody}
          renderItem={({ item: g }) => (
            <View style={styles.group}>
              <Text style={styles.day}>{g.label}</Text>
              {g.items.map((n) => {
                const k = kind[n.type];
                const time = formatDateTime(n.createdAt).slice(0, 5);
                return (
                  <Pressable
                    key={n.id}
                    accessibilityRole="button"
                    accessibilityLabel={vi.notifications.itemLabel(
                      n.title,
                      n.body ?? null,
                      time,
                      !n.readAt,
                    )}
                    onPress={() => open(n)}
                    style={[styles.item, !n.readAt && styles.itemUnread]}
                  >
                    <View style={[styles.icon, { backgroundColor: k.bg }]}>
                      <Icon name={k.icon} size={22} color={k.fg} />
                    </View>
                    <View style={{ flex: 1, gap: 2 }}>
                      <Text style={styles.title}>{n.title}</Text>
                      {n.body ? <Text style={styles.body}>{n.body}</Text> : null}
                      <Text style={styles.time}>{time}</Text>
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
      style={[styles.chip, on && styles.chipOn]}
    >
      <Text style={[styles.chipText, on && styles.chipTextOn]}>{label}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  head: { backgroundColor: color.surface },
  readAll: { minHeight: size.touchTarget, justifyContent: 'center', paddingHorizontal: space[3] },
  readAllText: { color: color.primary, fontSize: 15, fontFamily: fonts.bold },
  chips: {
    flexDirection: 'row',
    gap: space[2],
    paddingHorizontal: space[4],
    paddingTop: space[1],
    paddingBottom: space[2],
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
  chip: {
    minHeight: size.touchTarget,
    justifyContent: 'center',
    paddingHorizontal: 14,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: color.border,
    backgroundColor: color.surface,
  },
  chipOn: { backgroundColor: color.primary, borderColor: color.primary },
  chipText: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.bold },
  chipTextOn: { color: color.textOnPrimary },
  listBody: { gap: 10, paddingBottom: space[6] },
  group: { gap: 10 },
  day: {
    fontSize: fontSize.small,
    letterSpacing: 1.2,
    textTransform: 'uppercase',
    color: color.textMuted,
    fontFamily: fonts.bold,
    paddingTop: space[2],
    paddingHorizontal: 2,
  },
  item: {
    flexDirection: 'row',
    gap: space[3],
    alignItems: 'flex-start',
    backgroundColor: color.surface,
    borderRadius: 16,
    borderWidth: 1,
    borderColor: color.divider,
    padding: 14,
  },
  itemUnread: { backgroundColor: color.rowHighlight, borderColor: color.primaryBorder },
  icon: {
    width: 44,
    height: 44,
    borderRadius: radius.lg,
    alignItems: 'center',
    justifyContent: 'center',
  },
  title: { fontSize: 17, color: color.text, fontFamily: fonts.bold, paddingRight: space[4] },
  body: { fontSize: 15, color: color.textMuted, fontFamily: fonts.regular },
  time: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  dot: {
    position: 'absolute',
    top: 16,
    right: 14,
    width: 10,
    height: 10,
    borderRadius: radius.pill,
    backgroundColor: color.brand,
  },
});
