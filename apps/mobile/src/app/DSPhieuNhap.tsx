import { router } from 'expo-router';
import { useState } from 'react';
import type { ReceiptTab } from '@htx/api-client';
import { vi } from '@htx/shared';
import { Button } from '@/components/Button';
import { Badge } from '@/components/production';
import { FilterChips, ListCard, ListRow, SearchBox } from '@/components/listParts';
import { AppBar, Empty, LoadError, Loading, Screen } from '@/components/ui';
import { WaitingBadge } from '@/components/Waiting';
import { useReceipts, useStock } from '@/hooks/useInventory';
import { useWaitingReceipts } from '@/hooks/usePending';
import { useHome } from '@/hooks/usePlatform';
import { receiptRowText } from '@/logic/inventory';
import { canWrite, dm } from '@/logic/production';

type Tab = 'all' | ReceiptTab;

/** Danh sách phiếu nhập kho (FN-18 B1): tìm số phiếu, nhà cung cấp; tab Tất cả / Mua / Được cấp. */
export default function DSPhieuNhap() {
  const home = useHome();
  const stock = useStock();
  const [q, setQ] = useState('');
  const [tab, setTab] = useState<Tab>('all');
  const list = useReceipts(q, tab === 'all' ? null : tab);
  const write = canWrite(home.data?.modules, 'inventory');
  const saved = list.data?.items ?? [];
  // Phiếu vừa gửi xong mà danh sách đã có thì bỏ bản trên máy.
  const waiting = useWaitingReceipts(q, tab === 'all' ? null : tab).filter(
    (w) => !saved.some((r) => r.id === w.id),
  );
  const items = [...waiting, ...saved.map((r) => ({ ...r, waiting: undefined }))];
  const c = list.data?.counts;
  const tabs: readonly { value: Tab; label: string }[] = [
    { value: 'all', label: vi.common.withCount(vi.receipt.tabAll, c?.all ?? 0) },
    { value: 'purchase', label: vi.common.withCount(vi.receipt.tabPurchase, c?.purchase ?? 0) },
    { value: 'supplied', label: vi.common.withCount(vi.receipt.tabSupplied, c?.supplied ?? 0) },
  ];
  return (
    <Screen
      bar={<AppBar title={vi.receipt.listTitle} sub={stock.data?.warehouseName} />}
      footer={
        write ? (
          <Button title={vi.receipt.add} onPress={() => router.push('/PhieuNhap')} />
        ) : undefined
      }
    >
      <SearchBox value={q} onChangeText={setQ} placeholder={vi.receipt.search} />
      <FilterChips<Tab> options={tabs} value={tab} onChange={setTab} />
      {list.isPending ? <Loading /> : null}
      {list.isError ? <LoadError error={list.error} onRetry={() => void list.refetch()} /> : null}
      {list.data && items.length === 0 ? <Empty text={vi.receipt.empty} /> : null}
      {items.length > 0 ? (
        <ListCard>
          {items.map((r, i) => (
            <ListRow
              key={r.id}
              first={i === 0}
              title={[r.code, r.supplierName].filter(Boolean).join(' · ') || vi.receipt.title}
              sub={(() => {
                const t = receiptRowText(r);
                return vi.receipt.row(dm(r.receivedOn), t.materials, t.total);
              })()}
              right={
                r.cancelled ? (
                  <Badge text={vi.receipt.cancelled} tone="danger" />
                ) : (
                  <Badge
                    text={r.source === 'purchase' ? vi.receipt.tabPurchase : vi.receipt.tabSupplied}
                    tone={r.source === 'purchase' ? 'info' : 'ok'}
                  />
                )
              }
              extra={<WaitingBadge waiting={r.waiting} />}
              disabled={r.waiting !== undefined}
              onPress={() => router.push({ pathname: '/SuaPhieuNhap', params: { id: r.id } })}
            />
          ))}
        </ListCard>
      ) : null}
    </Screen>
  );
}
