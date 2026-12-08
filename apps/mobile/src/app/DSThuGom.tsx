import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import type { CollectionStatus, CollectionTicket } from '@htx/api-client';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Badge, Chips, s } from '@/components/production';
import { AppBar, Empty, LoadError, Loading, Screen } from '@/components/ui';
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
      <TextField label={vi.collection.search} value={q} onChangeText={setQ} autoCorrect={false} />
      <Chips<Tab>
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
      {list.isError ? <LoadError onRetry={() => void list.refetch()} /> : null}
      {list.data?.items.length === 0 ? <Empty text={vi.collection.empty} /> : null}
      {list.data?.items.map((t) => (
        <Pressable
          key={t.id}
          accessibilityRole="button"
          onPress={() => open(t)}
          style={[s.item, { gap: space[1] }]}
        >
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={[s.checkLabel, { flex: 1 }]}>
              {vi.collection.rowTitle(t.code, t.staffName)}
            </Text>
            <Badge text={vi.collection.status[t.status]} tone={tone(t)} />
          </View>
          <Text style={s.muted}>{collectionRow(t)}</Text>
        </Pressable>
      ))}
    </Screen>
  );
}
