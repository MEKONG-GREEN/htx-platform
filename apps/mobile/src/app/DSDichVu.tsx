import { router } from 'expo-router';
import { useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import type { ServiceTab } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Badge } from '@/components/production';
import { FilterChips, KpiPanel, ListCard, ListRow } from '@/components/listParts';
import { AppBar, Empty, LoadError, Loading, Screen, fonts } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useServices } from '@/hooks/useSales';
import { useStock } from '@/hooks/useInventory';
import { qty } from '@/logic/inventory';
import { canWrite, seasonName } from '@/logic/production';
import { compactMoney } from '@/logic/money';
import { serviceName, serviceRow } from '@/logic/sales';

type Tab = 'all' | ServiceTab;

/**
 * Phiếu thuê, mua dịch vụ (DSDichVu, FN-20 B1) theo thiết kế DSDichVu: vụ đang chạy theo hôm nay (G6-20), tab có số
 * phiếu, ô Ngày công và Tiền dịch vụ (phiếu chưa hủy), chân chỉ có "+ Tạo dịch vụ" (không ô tìm, không nút báo cáo).
 */
export default function DSDichVu() {
  const home = useHome();
  const stock = useStock();
  const [tab, setTab] = useState<Tab>('all');
  const list = useServices('', tab === 'all' ? null : tab);
  const write = canWrite(home.data?.modules, 'service');
  const d = list.data;
  const c = d?.counts;
  const tabs: { value: Tab; label: string }[] = [
    { value: 'all', label: vi.service.tabAll(c?.all ?? 0) },
    { value: 'material', label: vi.service.tabMaterial(c?.material ?? 0) },
    { value: 'machine', label: vi.service.tabMachine(c?.machine ?? 0) },
    { value: 'other', label: vi.service.tabOther(c?.other ?? 0) },
  ];
  return (
    <Screen
      bar={
        <>
          <AppBar
            title={vi.service.listTitle}
            sub={
              d?.season
                ? vi.service.season(seasonName(d.season.kind, d.season.year))
                : vi.service.noSeason
            }
          />
          <FilterChips<Tab> strip options={tabs} value={tab} onChange={setTab} />
        </>
      }
      footer={
        write ? (
          <Button title={vi.service.add} onPress={() => router.push('/PhieuDichVu')} />
        ) : undefined
      }
    >
      {d ? (
        <KpiPanel
          items={[
            [vi.service.kpiDays, vi.service.kpiDaysValue(qty(d.workDays))],
            [vi.service.kpiAmount, compactMoney(d.amount, true)],
          ]}
        />
      ) : null}
      {list.isPending ? <Loading /> : null}
      {list.isError ? <LoadError onRetry={() => void list.refetch()} /> : null}
      {d?.items.length === 0 ? <Empty text={vi.service.empty} /> : null}
      {d && d.items.length > 0 ? (
        <ListCard>
          {d.items.map((t, i) => (
            <ListRow
              key={t.id}
              first={i === 0}
              chevron={false}
              title={serviceName(t)}
              sub={`${serviceRow(t, stock.data?.warehouseName ?? null)}${
                t.payment === 'debt' && !t.cancelled ? ` · ${vi.service.debt}` : ''
              }`}
              right={
                <View style={st.right}>
                  <Text style={st.amount}>{compactMoney(t.amount)}</Text>
                  <View>
                    <Badge
                      text={vi.service.status[t.status]}
                      tone={t.status === 'running' ? 'info' : t.status === 'done' ? 'ok' : 'danger'}
                    />
                  </View>
                </View>
              }
              onPress={() => router.push({ pathname: '/SuaDichVu', params: { id: t.id } })}
            />
          ))}
        </ListCard>
      ) : null}
    </Screen>
  );
}

const st = StyleSheet.create({
  right: { alignItems: 'flex-end', gap: space[1] },
  amount: { fontSize: 15, color: color.text, fontFamily: fonts.bold },
});
