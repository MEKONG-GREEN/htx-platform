import type { Notification } from '@htx/api-client';
import { vi } from '@htx/shared';
import { isoDay } from './home';

export interface NotificationGroup {
  label: string;
  items: Notification[];
}

const ddmm = (iso: string) => `${iso.slice(8, 10)}/${iso.slice(5, 7)}`;

/** Nhóm theo ngày giờ Việt Nam: "Hôm nay · 30/11", "Hôm qua · 29/11", rồi "27/11" (artboard ThongBao). */
export function groupByDay(items: readonly Notification[], now: Date): NotificationGroup[] {
  const today = isoDay(now);
  const yesterday = isoDay(new Date(now.getTime() - 24 * 3600 * 1000));
  const groups: NotificationGroup[] = [];
  for (const n of items) {
    const day = isoDay(new Date(n.createdAt));
    const label =
      day === today
        ? vi.notifications.today(ddmm(day))
        : day === yesterday
          ? vi.notifications.yesterday(ddmm(day))
          : ddmm(day);
    const last = groups.at(-1);
    if (last?.label === label) last.items.push(n);
    else groups.push({ label, items: [n] });
  }
  return groups;
}
