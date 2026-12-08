import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import type { LinkTab } from '@htx/api-client';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Badge, Chips, s } from '@/components/production';
import { AppBar, Empty, LoadError, Loading, Screen } from '@/components/ui';
import { useLinks } from '@/hooks/useLink';
import { useHome } from '@/hooks/usePlatform';
import { linkBadge, linkSub, linkTarget, linkTitle } from '@/logic/link';
import { isManager } from '@/logic/production';

/**
 * Liên kết HTX (DSLienKet, FN-26 B1): tab Đang liên kết / Chờ duyệt / Đã gửi (G7-21). Chỉ Quản lý HTX gửi, đồng ý,
 * từ chối (G7-20); Cán bộ HTX có quyền module chỉ xem.
 */
export default function DSLienKet() {
  const home = useHome();
  const [q, setQ] = useState('');
  const [tab, setTab] = useState<LinkTab>('active');
  const list = useLinks(q, tab);
  const c = list.data?.counts;
  return (
    <Screen
      bar={<AppBar title={vi.link.listTitle} sub={vi.link.listSub} />}
      footer={
        isManager(home.data) ? (
          <Button title={vi.link.add} onPress={() => router.push('/TaoLienKet')} />
        ) : undefined
      }
    >
      <TextField label={vi.link.search} value={q} onChangeText={setQ} autoCorrect={false} />
      <Chips<LinkTab>
        options={[
          { value: 'active', label: vi.link.tabActive(c?.active ?? 0) },
          { value: 'incoming', label: vi.link.tabIncoming(c?.incoming ?? 0) },
          { value: 'sent', label: vi.link.tabSent(c?.sent ?? 0) },
        ]}
        value={tab}
        onChange={setTab}
      />
      {list.isPending ? <Loading /> : null}
      {list.isError ? <LoadError onRetry={() => void list.refetch()} /> : null}
      {list.data?.items.length === 0 ? <Empty text={vi.link.empty} /> : null}
      {list.data?.items.map((l) => {
        const b = linkBadge(l);
        return (
          <Pressable
            key={l.id}
            accessibilityRole="button"
            onPress={() => router.push({ pathname: linkTarget(l), params: { id: l.id } })}
            style={[s.item, { gap: space[1] }]}
          >
            <Text style={s.checkLabel}>{linkTitle(l)}</Text>
            <View style={[s.row, { justifyContent: 'space-between' }]}>
              <Text style={[s.muted, { flex: 1 }]}>{linkSub(l)}</Text>
              <Badge text={b.text} tone={b.tone} />
            </View>
          </Pressable>
        );
      })}
    </Screen>
  );
}
