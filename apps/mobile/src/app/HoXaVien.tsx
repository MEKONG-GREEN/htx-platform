import { Redirect, router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import type { RecordStatus } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { SelectField } from '@/components/SelectField';
import { TextField } from '@/components/TextField';
import { Badge, Chips, s } from '@/components/production';
import { AppBar, Empty, GhostButton, LoadError, Loading, Screen } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useStaffList } from '@/hooks/useStaff';
import { canWrite } from '@/logic/production';

type Tab = 'all' | RecordStatus;
const ALL = '';

/**
 * Danh sách Cán bộ HTX (FN-13 B2): tìm theo mã, tên, CCCD, SĐT; tab Tất cả / Đang làm việc / Ngừng; lọc ấp. SĐT đã
 * che từ máy chủ (BR-04). Chưa có hồ sơ nào thì sang HoXaVienTrong.
 */
export default function HoXaVien() {
  const home = useHome();
  const [q, setQ] = useState('');
  const [tab, setTab] = useState<Tab>('all');
  const [hamlet, setHamlet] = useState<string | null>(null);
  const list = useStaffList({ q, status: tab === 'all' ? null : tab, hamlet });
  const write = canWrite(home.data?.modules, 'staff');
  if (list.isPending) return <Loading />;
  if (list.isError) return <LoadError onRetry={() => void list.refetch()} />;
  const d = list.data;
  if (d.allCount === 0 && !q && !hamlet) return <Redirect href="/HoXaVienTrong" />;
  return (
    <Screen
      bar={
        <AppBar
          title={vi.staff.title}
          sub={
            d.declaredCount === null
              ? vi.staff.entered(d.allCount)
              : vi.staff.declared(d.declaredCount, d.allCount)
          }
          right={<GhostButton small title={vi.staff.teams} onPress={() => router.push('/DSTo')} />}
        />
      }
      footer={
        write ? <Button title={vi.staff.add} onPress={() => router.push('/ThemHo')} /> : undefined
      }
    >
      <TextField label={vi.staff.search} value={q} onChangeText={setQ} autoCorrect={false} />
      <Chips<Tab>
        options={[
          { value: 'all', label: `${vi.staff.tabAll} ${d.allCount}` },
          { value: 'active', label: `${vi.staff.tabActive} ${d.activeCount}` },
          { value: 'inactive', label: `${vi.staff.tabInactive} ${d.inactiveCount}` },
        ]}
        value={tab}
        onChange={setTab}
      />
      <SelectField
        label={vi.staff.filter}
        value={hamlet ?? ALL}
        options={[
          { value: ALL, label: vi.staff.hamletAll },
          ...d.hamlets.map((h) => ({ value: h, label: vi.staff.hamletOne(h) })),
        ]}
        onChange={(v) => setHamlet(v === ALL ? null : v)}
      />
      <Text style={s.muted}>{vi.staff.results(d.total)}</Text>
      {d.items.length === 0 ? <Empty /> : null}
      {d.items.map((p) => (
        <Pressable
          key={p.id}
          accessibilityRole="button"
          onPress={() => router.push({ pathname: '/ChiTietHo', params: { id: p.id } })}
          style={[s.item, { gap: space[1] }]}
        >
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.checkLabel}>{p.fullName}</Text>
            <Badge
              text={p.status === 'active' ? vi.staff.active : vi.staff.inactive}
              tone={p.status === 'active' ? 'ok' : 'neutral'}
            />
          </View>
          <Text style={s.muted}>{[p.code, p.hamlet, p.phone].filter(Boolean).join(' · ')}</Text>
          <Text style={s.muted}>
            {vi.staff.crop} {formatArea(p.cropAreaHa ?? '0')} · {vi.staff.livestock}{' '}
            {formatArea(p.livestockAreaHa ?? '0')}
          </Text>
        </Pressable>
      ))}
    </Screen>
  );
}
