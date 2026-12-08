import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import type { ServiceTab } from '@htx/api-client';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Badge, Chips, s } from '@/components/production';
import { AppBar, Card, Empty, GhostButton, LoadError, Loading, Screen } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useServices } from '@/hooks/useSales';
import { useStock } from '@/hooks/useInventory';
import { qty } from '@/logic/inventory';
import { canWrite, seasonName } from '@/logic/production';
import { serviceName, serviceRow, shortMoney } from '@/logic/sales';

type Tab = 'all' | ServiceTab;

/**
 * Phiếu thuê, mua dịch vụ (DSDichVu, FN-20 B1): vụ đang chạy theo hôm nay (G6-20), tab có số phiếu, ô Ngày công và
 * Tiền dịch vụ (phiếu chưa hủy). Nút Báo cáo máy móc (G6-18).
 */
export default function DSDichVu() {
  const home = useHome();
  const stock = useStock();
  const [q, setQ] = useState('');
  const [tab, setTab] = useState<Tab>('all');
  const list = useServices(q, tab === 'all' ? null : tab);
  const write = canWrite(home.data?.modules, 'service');
  const d = list.data;
  const c = d?.counts;
  return (
    <Screen
      bar={
        <AppBar
          title={vi.service.listTitle}
          sub={
            d?.season
              ? vi.service.season(seasonName(d.season.kind, d.season.year))
              : vi.service.noSeason
          }
        />
      }
      footer={
        <View style={{ gap: space[2] }}>
          {write ? (
            <Button title={vi.service.add} onPress={() => router.push('/PhieuDichVu')} />
          ) : null}
          <GhostButton title={vi.service.report} onPress={() => router.push('/BaoCaoMay')} />
        </View>
      }
    >
      <TextField label={vi.service.search} value={q} onChangeText={setQ} autoCorrect={false} />
      <Chips<Tab>
        options={[
          { value: 'all', label: vi.service.tabAll(c?.all ?? 0) },
          { value: 'material', label: vi.service.tabMaterial(c?.material ?? 0) },
          { value: 'machine', label: vi.service.tabMachine(c?.machine ?? 0) },
          { value: 'other', label: vi.service.tabOther(c?.other ?? 0) },
        ]}
        value={tab}
        onChange={setTab}
      />
      {d ? (
        <View style={[s.row, { gap: space[2] }]}>
          <Card style={{ flex: 1, gap: space[1] }}>
            <Text style={s.muted}>{vi.service.kpiDays}</Text>
            <Text style={s.checkLabel}>{vi.service.kpiDaysValue(qty(d.workDays))}</Text>
          </Card>
          <Card style={{ flex: 1, gap: space[1] }}>
            <Text style={s.muted}>{vi.service.kpiAmount}</Text>
            <Text style={s.checkLabel}>{shortMoney(d.amount, true)}</Text>
          </Card>
        </View>
      ) : null}
      {list.isPending ? <Loading /> : null}
      {list.isError ? <LoadError onRetry={() => void list.refetch()} /> : null}
      {d?.items.length === 0 ? <Empty text={vi.service.empty} /> : null}
      {d?.items.map((t) => (
        <Pressable
          key={t.id}
          accessibilityRole="button"
          onPress={() => router.push({ pathname: '/SuaDichVu', params: { id: t.id } })}
          style={[s.item, { gap: space[1] }]}
        >
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={[s.checkLabel, { flex: 1 }]}>{serviceName(t)}</Text>
            <Text style={s.strong}>{shortMoney(t.amount)}</Text>
          </View>
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={[s.muted, { flex: 1 }]}>
              {serviceRow(t, stock.data?.warehouseName ?? null)}
              {t.payment === 'debt' && !t.cancelled ? ` · ${vi.service.debt}` : ''}
            </Text>
            <Badge
              text={vi.service.status[t.status]}
              tone={t.status === 'running' ? 'info' : t.status === 'done' ? 'ok' : 'danger'}
            />
          </View>
        </Pressable>
      ))}
    </Screen>
  );
}
