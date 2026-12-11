import { router } from 'expo-router';
import { useState } from 'react';
import type { TaskTab } from '@htx/api-client';
import { vi } from '@htx/shared';
import { Button } from '@/components/Button';
import { FilterChips, ListCard, ListRow, SearchBox } from '@/components/listParts';
import { Badge } from '@/components/production';
import { AppBar, Empty, LoadError, Loading, Screen } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useTasks } from '@/hooks/useTask';
import { canWrite } from '@/logic/production';
import { taskBadge, taskRow } from '@/logic/task';

/** Danh sách việc đã giao (DSGiaoViec, FN-25 B1): tab Đang làm / Quá hạn / Xong (G7-03), tìm theo việc, người nhận. */
export default function DSGiaoViec() {
  const home = useHome();
  const [q, setQ] = useState('');
  const [tab, setTab] = useState<TaskTab>('active');
  const list = useTasks(q, tab);
  const write = canWrite(home.data?.modules, 'task');
  const c = list.data?.counts;
  const items = list.data?.items ?? [];
  return (
    <Screen
      bar={<AppBar title={vi.task.listTitle} sub={vi.task.listSub} />}
      footer={
        write ? <Button title={vi.task.add} onPress={() => router.push('/GiaoViec')} /> : undefined
      }
    >
      <SearchBox value={q} onChangeText={setQ} placeholder={vi.task.search} />
      <FilterChips<TaskTab>
        options={[
          { value: 'active', label: vi.task.tabActive(c?.active ?? 0) },
          { value: 'overdue', label: vi.task.tabOverdue(c?.overdue ?? 0) },
          { value: 'done', label: vi.task.tabDone(c?.done ?? 0) },
        ]}
        value={tab}
        onChange={setTab}
      />
      {list.isPending ? <Loading /> : null}
      {list.isError ? <LoadError onRetry={() => void list.refetch()} /> : null}
      {list.data && items.length === 0 ? <Empty text={vi.task.empty} /> : null}
      {items.length > 0 ? (
        <ListCard>
          {items.map((t, i) => {
            const b = taskBadge(t);
            return (
              <ListRow
                key={t.id}
                first={i === 0}
                title={t.title}
                sub={taskRow(t)}
                right={<Badge text={b.text} tone={b.tone} />}
                onPress={() => router.push({ pathname: '/ChiTietViec', params: { id: t.id } })}
              />
            );
          })}
        </ListCard>
      ) : null}
    </Screen>
  );
}
