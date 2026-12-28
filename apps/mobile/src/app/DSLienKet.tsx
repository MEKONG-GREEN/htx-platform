import { router } from 'expo-router';
import { useState } from 'react';
import type { LinkTab } from '@htx/api-client';
import { vi } from '@htx/shared';
import { Button } from '@/components/Button';
import { FilterChips, ListCard, ListRow, SearchBox } from '@/components/listParts';
import { Badge } from '@/components/production';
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
  const items = list.data?.items ?? [];
  return (
    <Screen
      bar={<AppBar title={vi.link.listTitle} sub={vi.link.listSub} />}
      footer={
        isManager(home.data) ? (
          <Button title={vi.link.add} onPress={() => router.push('/TaoLienKet')} />
        ) : undefined
      }
    >
      <SearchBox value={q} onChangeText={setQ} placeholder={vi.link.search} />
      <FilterChips<LinkTab>
        options={[
          { value: 'active', label: vi.link.tabActive(c?.active ?? 0) },
          { value: 'incoming', label: vi.link.tabIncoming(c?.incoming ?? 0) },
          { value: 'sent', label: vi.link.tabSent(c?.sent ?? 0) },
        ]}
        value={tab}
        onChange={setTab}
      />
      {list.isPending ? <Loading /> : null}
      {list.isError ? <LoadError error={list.error} onRetry={() => void list.refetch()} /> : null}
      {list.data && items.length === 0 ? <Empty text={vi.link.empty} /> : null}
      {items.length > 0 ? (
        <ListCard>
          {items.map((l, i) => {
            const b = linkBadge(l);
            return (
              <ListRow
                key={l.id}
                first={i === 0}
                title={linkTitle(l)}
                sub={linkSub(l)}
                right={<Badge text={b.text} tone={b.tone} />}
                onPress={() => router.push({ pathname: linkTarget(l), params: { id: l.id } })}
              />
            );
          })}
        </ListCard>
      ) : null}
    </Screen>
  );
}
