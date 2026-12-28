import { router } from 'expo-router';
import { useState } from 'react';
import type { IssuePurpose } from '@htx/api-client';
import { vi } from '@htx/shared';
import { Button } from '@/components/Button';
import { Badge } from '@/components/production';
import { FilterChips, ListCard, ListRow, SearchBox } from '@/components/listParts';
import { AppBar, Empty, LoadError, Loading, Screen } from '@/components/ui';
import { WaitingBadge } from '@/components/Waiting';
import { useIssues, useStock } from '@/hooks/useInventory';
import { useWaitingIssues } from '@/hooks/usePending';
import { useHome } from '@/hooks/usePlatform';
import { qty } from '@/logic/inventory';
import { canWrite, dm } from '@/logic/production';

type Tab = 'all' | IssuePurpose;

/** Nhãn mục đích ở dòng phiếu (gọn như thiết kế): Kế hoạch (xanh lá), Bán cho hộ (xanh dương), Khác (xám). */
const PURPOSE_BADGE: Record<IssuePurpose, { text: string; tone: 'ok' | 'info' | 'neutral' }> = {
  plan: { text: vi.issue.badgePlan, tone: 'ok' },
  sale: { text: vi.issue.badgeSale, tone: 'info' },
  other: { text: vi.issue.tabOther, tone: 'neutral' },
};

/**
 * Danh sách phiếu xuất kho (FN-19 B1) theo thiết kế DSPhieuXuat: tìm số phiếu, kế hoạch; tab Tất cả / Cho kế hoạch /
 * Bán cho thành viên kèm số phiếu. Phiếu xuất "Khác" chỉ nằm trong Tất cả (thiết kế không có tab riêng).
 */
export default function DSPhieuXuat() {
  const home = useHome();
  const stock = useStock();
  const [q, setQ] = useState('');
  const [tab, setTab] = useState<Tab>('all');
  const list = useIssues(q, tab === 'all' ? null : tab);
  const write = canWrite(home.data?.modules, 'inventory');
  const saved = list.data?.items ?? [];
  // Phiếu vừa gửi xong mà danh sách đã có thì bỏ bản trên máy.
  const waiting = useWaitingIssues(q, tab === 'all' ? null : tab).filter(
    (w) => !saved.some((x) => x.id === w.id),
  );
  const items = [...waiting, ...saved.map((x) => ({ ...x, waiting: undefined }))];
  const c = list.data?.counts;
  const tabs: readonly { value: Tab; label: string }[] = [
    { value: 'all', label: vi.common.withCount(vi.issue.tabAll, c?.all ?? 0) },
    { value: 'plan', label: vi.common.withCount(vi.issue.tabPlan, c?.plan ?? 0) },
    { value: 'sale', label: vi.common.withCount(vi.issue.tabSale, c?.sale ?? 0) },
  ];
  return (
    <Screen
      bar={<AppBar title={vi.issue.listTitle} sub={stock.data?.warehouseName} />}
      footer={
        write ? (
          <Button title={vi.issue.add} onPress={() => router.push('/PhieuXuat')} />
        ) : undefined
      }
    >
      <SearchBox value={q} onChangeText={setQ} placeholder={vi.issue.search} />
      <FilterChips<Tab> options={tabs} value={tab} onChange={setTab} />
      {list.isPending ? <Loading /> : null}
      {list.isError ? <LoadError error={list.error} onRetry={() => void list.refetch()} /> : null}
      {list.data && items.length === 0 ? <Empty text={vi.issue.empty} /> : null}
      {items.length > 0 ? (
        <ListCard>
          {items.map((x, i) => {
            const badge = x.cancelled
              ? { text: vi.issue.cancelled, tone: 'danger' as const }
              : PURPOSE_BADGE[x.purpose];
            return (
              <ListRow
                key={x.id}
                first={i === 0}
                title={[x.code, x.target].filter(Boolean).join(' · ') || vi.issue.title}
                extra={<WaitingBadge waiting={x.waiting} />}
                disabled={x.waiting !== undefined}
                sub={vi.issue.row(
                  dm(x.issuedOn),
                  x.lines.map((l) => `${l.materialName} ${qty(l.qty)} ${l.unit}`).join(', '),
                  x.stepName,
                  x.payment === 'debt',
                )}
                right={<Badge text={badge.text} tone={badge.tone} />}
                onPress={() => router.push({ pathname: '/ChiTietPhieuXuat', params: { id: x.id } })}
              />
            );
          })}
        </ListCard>
      ) : null}
    </Screen>
  );
}
