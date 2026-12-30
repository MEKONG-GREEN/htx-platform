import { router } from 'expo-router';
import { useState } from 'react';
import type { CollectionStatus, CollectionTicket } from '@htx/api-client';
import { vi } from '@htx/shared';
import { Button } from '@/components/Button';
import { FilterChips, ListCard, ListRow, SearchBox } from '@/components/listParts';
import { AppBar, Empty, LoadError, Loading, Screen } from '@/components/ui';
import { WaitingBadge } from '@/components/Waiting';
import { useHome } from '@/hooks/usePlatform';
import { useCollections } from '@/hooks/useSales';
import { canWrite, isManager, seasonName } from '@/logic/production';
import { collectionRow } from '@/logic/sales';

type Tab = 'all' | Exclude<CollectionStatus, 'ended'>;

const tone = (t: CollectionTicket) =>
  t.status === 'waiting_weigh'
    ? 'info'
    : t.status === 'waiting_review'
      ? 'danger'
      : t.status === 'done'
        ? 'ok'
        : 'neutral';

/**
 * Thu gom rơm (DSThuGom, FN-23 B1): vụ đang chạy (G6-20), tab Chờ cân / Chờ duyệt / Đã xong. Chờ cân có lô Nháp mở
 * CanMau; Chờ duyệt mở DuyetLo cho Quản lý HTX; còn lại mở PhieuThuGom.
 */
export default function DSThuGom() {
  const home = useHome();
  const [q, setQ] = useState('');
  const [tab, setTab] = useState<Tab>('all');
  const list = useCollections(q, tab === 'all' ? null : tab);
  const write = canWrite(home.data?.modules, 'sales');
  const c = list.data?.counts;
  const season = list.data?.season
    ? seasonName(list.data.season.kind, list.data.season.year)
    : null;
  const open = (t: CollectionTicket) => {
    if (t.batchId && t.batchStatus === 'draft' && write) {
      router.push({ pathname: '/CanMau', params: { id: t.batchId } });
    } else if (t.batchId && t.batchStatus === 'waiting_review' && isManager(home.data)) {
      router.push({ pathname: '/DuyetLo', params: { id: t.batchId } });
    } else router.push({ pathname: '/PhieuThuGom', params: { id: t.id } });
  };
  const items = list.data?.items ?? [];
  return (
    <Screen
      bar={
        <AppBar
          title={vi.collection.listTitle}
          sub={vi.collection.listSub(home.data?.htxName ?? '', season)}
        />
      }
      footer={
        write ? (
          <Button title={vi.collection.add} onPress={() => router.push('/ThuGom')} />
        ) : undefined
      }
    >
      <SearchBox value={q} onChangeText={setQ} placeholder={vi.collection.search} />
      <FilterChips<Tab>
        options={[
          { value: 'all', label: vi.collection.tabAll(c?.all ?? 0) },
          { value: 'waiting_weigh', label: vi.collection.tabWeigh(c?.waitingWeigh ?? 0) },
          { value: 'waiting_review', label: vi.collection.tabReview(c?.waitingReview ?? 0) },
          { value: 'done', label: vi.collection.tabDone(c?.done ?? 0) },
        ]}
        value={tab}
        onChange={setTab}
      />
      {list.isPending ? <Loading /> : null}
      {list.isError ? <LoadError error={list.error} onRetry={() => void list.refetch()} /> : null}
      {list.data && items.length === 0 ? <Empty text={vi.collection.empty} /> : null}
      {items.length > 0 ? (
        <ListCard>
          {items.map((t, i) => (
            <ListRow
              key={t.id}
              first={i === 0}
              title={t.code ? vi.collection.rowTitle(t.code, t.staffName) : t.staffName}
              sub={collectionRow(t)}
              extra={<WaitingBadge waiting={t.waiting} />}
              badge={{ text: vi.collection.status[t.status], tone: tone(t) }}
              onPress={() => open(t)}
            />
          ))}
        </ListCard>
      ) : null}
    </Screen>
  );
}
