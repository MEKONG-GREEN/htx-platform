import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import type { IssuePurpose } from '@htx/api-client';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Badge, Chips, s } from '@/components/production';
import { AppBar, Empty, LoadError, Loading, Screen } from '@/components/ui';
import { useIssues, useStock } from '@/hooks/useInventory';
import { useHome } from '@/hooks/usePlatform';
import { qty } from '@/logic/inventory';
import { canWrite, dm } from '@/logic/production';

type Tab = 'all' | IssuePurpose;

/** Danh sách phiếu xuất kho (FN-19 B1): tìm số phiếu, kế hoạch; tab Tất cả / Cho kế hoạch / Bán cho cán bộ / Khác. */
export default function DSPhieuXuat() {
  const home = useHome();
  const stock = useStock();
  const [q, setQ] = useState('');
  const [tab, setTab] = useState<Tab>('all');
  const list = useIssues(q, tab === 'all' ? null : tab);
  const write = canWrite(home.data?.modules, 'inventory');
  return (
    <Screen
      bar={<AppBar title={vi.issue.listTitle} sub={stock.data?.warehouseName} />}
      footer={
        write ? (
          <Button title={vi.issue.add} onPress={() => router.push('/PhieuXuat')} />
        ) : undefined
      }
    >
      <TextField label={vi.issue.search} value={q} onChangeText={setQ} autoCorrect={false} />
      <Chips<Tab>
        options={[
          { value: 'all', label: vi.issue.tabAll },
          { value: 'plan', label: vi.issue.tabPlan },
          { value: 'sale', label: vi.issue.tabSale },
          { value: 'other', label: vi.issue.tabOther },
        ]}
        value={tab}
        onChange={setTab}
      />
      {list.isPending ? <Loading /> : null}
      {list.isError ? <LoadError onRetry={() => void list.refetch()} /> : null}
      {list.data?.items.length === 0 ? <Empty text={vi.issue.empty} /> : null}
      {list.data?.items.map((x) => (
        <Pressable
          key={x.id}
          accessibilityRole="button"
          onPress={() => router.push({ pathname: '/ChiTietPhieuXuat', params: { id: x.id } })}
          style={[s.item, { gap: space[1] }]}
        >
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.checkLabel}>{`${x.code} · ${x.target}`}</Text>
            {x.cancelled ? <Badge text={vi.issue.cancelled} tone="danger" /> : null}
          </View>
          <Text style={s.muted}>
            {vi.issue.row(
              dm(x.issuedOn),
              x.lines.map((l) => `${l.materialName} ${qty(l.qty)} ${l.unit}`).join(', '),
              x.stepName,
            )}
          </Text>
        </Pressable>
      ))}
    </Screen>
  );
}
