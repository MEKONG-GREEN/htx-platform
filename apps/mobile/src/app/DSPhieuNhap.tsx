import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import type { ReceiptTab } from '@htx/api-client';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Badge, Chips, s } from '@/components/production';
import { AppBar, Empty, LoadError, Loading, Screen } from '@/components/ui';
import { useReceipts, useStock } from '@/hooks/useInventory';
import { useHome } from '@/hooks/usePlatform';
import { money } from '@/logic/inventory';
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
  return (
    <Screen
      bar={<AppBar title={vi.receipt.listTitle} sub={stock.data?.warehouseName} />}
      footer={
        write ? (
          <Button title={vi.receipt.add} onPress={() => router.push('/PhieuNhap')} />
        ) : undefined
      }
    >
      <TextField label={vi.receipt.search} value={q} onChangeText={setQ} autoCorrect={false} />
      <Chips<Tab>
        options={[
          { value: 'all', label: vi.receipt.tabAll },
          { value: 'purchase', label: vi.receipt.tabPurchase },
          { value: 'supplied', label: vi.receipt.tabSupplied },
        ]}
        value={tab}
        onChange={setTab}
      />
      {list.isPending ? <Loading /> : null}
      {list.isError ? <LoadError onRetry={() => void list.refetch()} /> : null}
      {list.data?.items.length === 0 ? <Empty text={vi.receipt.empty} /> : null}
      {list.data?.items.map((r) => (
        <Pressable
          key={r.id}
          accessibilityRole="button"
          onPress={() => router.push({ pathname: '/SuaPhieuNhap', params: { id: r.id } })}
          style={[s.item, { gap: space[1] }]}
        >
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.checkLabel}>{[r.code, r.supplierName].filter(Boolean).join(' · ')}</Text>
            {r.cancelled ? (
              <Badge text={vi.receipt.cancelled} tone="danger" />
            ) : (
              <Badge
                text={r.source === 'purchase' ? vi.receipt.tabPurchase : vi.receipt.tabSupplied}
                tone={r.source === 'purchase' ? 'info' : 'ok'}
              />
            )}
          </View>
          <Text style={s.muted}>
            {vi.receipt.row(dm(r.receivedOn), r.materials.join(', '), money(r.total))}
          </Text>
        </Pressable>
      ))}
    </Screen>
  );
}
