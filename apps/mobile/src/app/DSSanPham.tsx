import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import type { Contract, ContractTab } from '@htx/api-client';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Badge, Chips, s } from '@/components/production';
import { AppBar, Empty, LoadError, Loading, Screen } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useContracts } from '@/hooks/useSales';
import { qty } from '@/logic/inventory';
import { canWrite, dm } from '@/logic/production';

type Tab = 'all' | ContractTab;

const tone = (c: Contract) =>
  c.status === 'pending'
    ? 'danger'
    : c.status === 'signed'
      ? 'ok'
      : c.status === 'cancelled'
        ? 'warn'
        : 'neutral';

/**
 * Hợp đồng bán hàng (DSSanPham, FN-21 B1). Đầu màn có thẻ Thu gom rơm và Bảng giá phụ phẩm (G6-18). Chờ ký mở
 * KyHopDong; Đã ký, Hoàn thành mở SuaDonBan.
 */
export default function DSSanPham() {
  const home = useHome();
  const [q, setQ] = useState('');
  const [tab, setTab] = useState<Tab>('all');
  const list = useContracts(q, tab === 'all' ? null : tab);
  const write = canWrite(home.data?.modules, 'sales');
  const c = list.data?.counts;
  const card = (title: string, sub: string, onPress: () => void) => (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={[s.item, { flexBasis: '47%', flexGrow: 1, gap: space[1] }]}
    >
      <Text style={s.checkLabel}>{title}</Text>
      <Text style={s.muted}>{sub}</Text>
    </Pressable>
  );
  return (
    <Screen
      bar={<AppBar title={vi.contract.listTitle} sub={vi.contract.listSub} />}
      footer={
        write ? (
          <Button title={vi.contract.add} onPress={() => router.push('/TaoDonBan')} />
        ) : undefined
      }
    >
      <View style={[s.row, { flexWrap: 'wrap', gap: space[2] }]}>
        {card(vi.contract.collectCard, vi.contract.collectCardSub, () => router.push('/DSThuGom'))}
        {card(vi.contract.priceCard, vi.contract.priceCardSub, () => router.push('/BangGia'))}
      </View>
      <TextField label={vi.contract.search} value={q} onChangeText={setQ} autoCorrect={false} />
      <Chips<Tab>
        options={[
          { value: 'all', label: vi.contract.tabAll(c?.all ?? 0) },
          { value: 'pending', label: vi.contract.tabPending(c?.pending ?? 0) },
          { value: 'signed', label: vi.contract.tabSigned(c?.signed ?? 0) },
          { value: 'completed', label: vi.contract.tabCompleted(c?.completed ?? 0) },
        ]}
        value={tab}
        onChange={setTab}
      />
      {list.isPending ? <Loading /> : null}
      {list.isError ? <LoadError onRetry={() => void list.refetch()} /> : null}
      {list.data?.items.length === 0 ? <Empty text={vi.contract.empty} /> : null}
      {list.data?.items.map((x) => (
        <Pressable
          key={x.id}
          accessibilityRole="button"
          onPress={() =>
            router.push({
              pathname: x.status === 'pending' ? '/KyHopDong' : '/SuaDonBan',
              params: { id: x.id },
            })
          }
          style={[s.item, { gap: space[1] }]}
        >
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={[s.checkLabel, { flex: 1 }]}>
              {vi.contract.rowTitle(x.code, x.buyerName)}
            </Text>
            <Badge
              text={x.cancelRequested ? vi.contract.cancelRequested : vi.contract.status[x.status]}
              tone={x.cancelRequested ? 'warn' : tone(x)}
            />
          </View>
          <Text style={s.muted}>
            {vi.contract.rowSub(x.productName, qty(x.qty), x.unit, dm(x.deliverFrom))}
          </Text>
        </Pressable>
      ))}
    </Screen>
  );
}
