import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import type { TaskTab } from '@htx/api-client';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Badge, Chips, s } from '@/components/production';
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
  return (
    <Screen
      bar={<AppBar title={vi.task.listTitle} sub={vi.task.listSub} />}
      footer={
        write ? <Button title={vi.task.add} onPress={() => router.push('/GiaoViec')} /> : undefined
      }
    >
      <TextField label={vi.task.search} value={q} onChangeText={setQ} autoCorrect={false} />
      <Chips<TaskTab>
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
      {list.data?.items.length === 0 ? <Empty text={vi.task.empty} /> : null}
      {list.data?.items.map((t) => {
        const b = taskBadge(t);
        return (
          <Pressable
            key={t.id}
            accessibilityRole="button"
            onPress={() => router.push({ pathname: '/ChiTietViec', params: { id: t.id } })}
            style={[s.item, { gap: space[1] }]}
          >
            <Text style={s.checkLabel}>{t.title}</Text>
            <View style={[s.row, { justifyContent: 'space-between' }]}>
              <Text style={[s.muted, { flex: 1 }]}>{taskRow(t)}</Text>
              <Badge text={b.text} tone={b.tone} />
            </View>
          </Pressable>
        );
      })}
    </Screen>
  );
}
