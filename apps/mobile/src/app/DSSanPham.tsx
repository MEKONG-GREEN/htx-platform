import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import type { Contract, ContractTab } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { FilterChips, ListCard, ListRow, SearchBox } from '@/components/listParts';
import { Icon, type IconName } from '@/components/icons';
import { AppBar, Empty, LoadError, Loading, Screen, cardShadow, fonts } from '@/components/ui';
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

/** Thẻ lối tắt đầu màn (Thu gom rơm, Bảng giá phụ phẩm). */
function Shortcut({
  icon,
  title,
  sub,
  onPress,
}: {
  icon: IconName;
  title: string;
  sub: string;
  onPress: () => void;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={({ pressed }) => [st.card, pressed && { opacity: 0.8 }]}
    >
      <View style={st.cardIcon}>
        <Icon name={icon} size={22} color={color.primary} />
      </View>
      <Text style={st.cardTitle}>{title}</Text>
      <Text style={st.cardSub}>{sub}</Text>
    </Pressable>
  );
}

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
  const items = list.data?.items ?? [];
  return (
    <Screen
      bar={<AppBar title={vi.contract.listTitle} sub={vi.contract.listSub} />}
      footer={
        write ? (
          <Button title={vi.contract.add} onPress={() => router.push('/TaoDonBan')} />
        ) : undefined
      }
    >
      <View style={st.cards}>
        <Shortcut
          icon="box"
          title={vi.contract.collectCard}
          sub={vi.contract.collectCardSub}
          onPress={() => router.push('/DSThuGom')}
        />
        <Shortcut
          icon="chart"
          title={vi.contract.priceCard}
          sub={vi.contract.priceCardSub}
          onPress={() => router.push('/BangGia')}
        />
      </View>
      <SearchBox value={q} onChangeText={setQ} placeholder={vi.contract.search} />
      <FilterChips<Tab>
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
      {list.isError ? <LoadError error={list.error} onRetry={() => void list.refetch()} /> : null}
      {list.data && items.length === 0 ? <Empty text={vi.contract.empty} /> : null}
      {items.length > 0 ? (
        <ListCard>
          {items.map((x, i) => (
            <ListRow
              key={x.id}
              first={i === 0}
              title={vi.contract.rowTitle(x.code, x.buyerName)}
              sub={vi.contract.rowSub(x.productName, qty(x.qty), x.unit, dm(x.deliverFrom))}
              badge={{
                text: x.cancelRequested
                  ? vi.contract.cancelRequested
                  : vi.contract.status[x.status],
                tone: x.cancelRequested ? 'warn' : tone(x),
              }}
              onPress={() =>
                router.push({
                  pathname: x.status === 'pending' ? '/KyHopDong' : '/SuaDonBan',
                  params: { id: x.id },
                })
              }
            />
          ))}
        </ListCard>
      ) : null}
    </Screen>
  );
}

const st = StyleSheet.create({
  cards: { flexDirection: 'row', gap: space[3] },
  card: {
    flex: 1,
    gap: 2,
    padding: 14,
    borderRadius: radius.lg,
    backgroundColor: color.surface,
    ...cardShadow,
  },
  cardIcon: {
    width: 40,
    height: 40,
    borderRadius: radius.md,
    backgroundColor: color.primarySoft,
    alignItems: 'center',
    justifyContent: 'center',
    marginBottom: space[1],
  },
  cardTitle: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  cardSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
});
