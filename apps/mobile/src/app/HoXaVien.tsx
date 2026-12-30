import { Redirect, router } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, TextInput, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import type { RecordStatus } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { SelectField } from '@/components/SelectField';
import { Icon } from '@/components/icons';
import { Badge } from '@/components/production';
import { AppBar, cardShadow, Empty, fonts, LoadError, Loading, Screen } from '@/components/ui';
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
  const insets = useSafeAreaInsets();
  const [q, setQ] = useState('');
  const [tab, setTab] = useState<Tab>('all');
  const [hamlet, setHamlet] = useState<string | null>(null);
  const [showFilter, setShowFilter] = useState(false);
  const list = useStaffList({ q, status: tab === 'all' ? null : tab, hamlet });
  const write = canWrite(home.data?.modules, 'staff');
  if (list.isPending) return <Loading />;
  if (list.isLoadingError) return <LoadError onRetry={() => void list.refetch()} />;
  const d = list.data;
  if (d.allCount === 0 && !q && !hamlet) return <Redirect href="/HoXaVienTrong" />;
  const tabs: { value: Tab; label: string; n: number }[] = [
    { value: 'all', label: vi.staff.tabAll, n: d.allCount },
    { value: 'active', label: vi.staff.tabActive, n: d.activeCount },
    { value: 'inactive', label: vi.staff.tabInactive, n: d.inactiveCount },
  ];
  const head = (
    <View style={styles.head}>
      <AppBar
        title={vi.staff.title}
        sub={
          d.declaredCount === null
            ? vi.staff.entered(d.allCount)
            : vi.staff.declared(d.declaredCount, d.allCount)
        }
        right={
          <View style={styles.barRight}>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={vi.staff.filter}
              accessibilityState={{ expanded: showFilter }}
              onPress={() => setShowFilter((v) => !v)}
              style={[styles.iconBtn, (showFilter || hamlet) && styles.iconBtnOn]}
            >
              <Icon name="filter" color={hamlet ? color.primary : color.text} />
            </Pressable>
          </View>
        }
      />
      <View style={styles.searchWrap}>
        <View style={styles.search}>
          <Icon name="search" size={20} color={color.textMuted} />
          <TextInput
            accessibilityLabel={vi.staff.search}
            placeholder={vi.staff.search}
            placeholderTextColor={color.textMuted}
            value={q}
            onChangeText={setQ}
            autoCorrect={false}
            style={styles.searchInput}
          />
        </View>
      </View>
      <View style={styles.tabs} accessibilityRole="tablist">
        {tabs.map((t) => {
          const on = t.value === tab;
          return (
            <Pressable
              key={t.value}
              accessibilityRole="tab"
              accessibilityState={{ selected: on }}
              onPress={() => setTab(t.value)}
              style={[styles.tab, on && styles.tabOn]}
            >
              <Text style={[styles.tabText, on && styles.tabTextOn]}>{t.label}</Text>
              <View style={[styles.count, on && styles.countOn]}>
                <Text style={[styles.countText, on && styles.tabTextOn]}>{t.n}</Text>
              </View>
            </Pressable>
          );
        })}
      </View>
    </View>
  );
  return (
    <View style={styles.fill}>
      <Screen bar={head}>
        {showFilter ? (
          <SelectField
            label={vi.staff.filter}
            value={hamlet ?? ALL}
            options={[
              { value: ALL, label: vi.staff.hamletAll },
              ...d.hamlets.map((h) => ({ value: h, label: vi.staff.hamletOne(h) })),
            ]}
            onChange={(v) => setHamlet(v === ALL ? null : v)}
          />
        ) : null}
        <Text style={styles.meta}>
          {hamlet ? vi.staff.hamletOne(hamlet) : vi.staff.hamletAll} · {vi.staff.results(d.total)}
        </Text>
        {d.items.length === 0 ? <Empty /> : null}
        {d.items.map((p) => (
          <Pressable
            key={p.id}
            accessibilityRole="button"
            onPress={() => router.push({ pathname: '/ChiTietHo', params: { id: p.id } })}
            style={({ pressed }) => [styles.card, pressed && styles.cardPressed]}
          >
            <View style={styles.cardTop}>
              <Text style={styles.name} numberOfLines={1}>
                {p.fullName}
              </Text>
              <Badge
                text={p.status === 'active' ? vi.staff.active : vi.staff.inactive}
                tone={p.status === 'active' ? 'ok' : 'neutral'}
              />
            </View>
            <Text style={styles.sub}>
              {[p.code, p.hamlet, p.phone].filter(Boolean).join(' · ')}
            </Text>
            <View style={styles.areas}>
              <Text style={styles.sub}>
                {vi.staff.crop}{' '}
                <Text style={styles.areaValue}>{formatArea(p.cropAreaHa ?? '0')}</Text>
              </Text>
              <Text style={styles.sub}>
                {vi.staff.livestock}{' '}
                <Text style={styles.areaValue}>{formatArea(p.livestockAreaHa ?? '0')}</Text>
              </Text>
            </View>
          </Pressable>
        ))}
        {write ? <View style={styles.fabSpace} /> : null}
      </Screen>
      {write ? (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={vi.staff.add}
          onPress={() => router.push('/ThemHo')}
          style={({ pressed }) => [
            styles.fab,
            { bottom: insets.bottom + space[6] },
            pressed && styles.fabPressed,
          ]}
        >
          <Icon name="plus" size={22} strokeWidth={2} color={color.textOnPrimary} />
          <Text style={styles.fabText}>{vi.staff.add}</Text>
        </Pressable>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  fill: { flex: 1, backgroundColor: color.background },
  head: { backgroundColor: color.surface },
  barRight: { flexDirection: 'row', alignItems: 'center', gap: space[1] },
  iconBtn: {
    width: 48,
    height: 48,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
  },
  iconBtnOn: { backgroundColor: color.primarySoft },
  searchWrap: { paddingHorizontal: space[4], paddingTop: space[3], paddingBottom: space[3] },
  search: {
    height: 48,
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[2],
    paddingHorizontal: space[4],
    borderWidth: 1.5,
    borderColor: color.border,
    borderRadius: radius.md,
    backgroundColor: color.surfaceAlt,
  },
  searchInput: {
    flex: 1,
    height: 46,
    fontSize: fontSize.body,
    color: color.text,
    fontFamily: fonts.regular,
  },
  tabs: {
    flexDirection: 'row',
    gap: space[4],
    paddingHorizontal: space[4],
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
  tab: {
    minHeight: size.touchTarget,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    paddingHorizontal: space[2],
    borderBottomWidth: 3,
    borderBottomColor: 'transparent',
  },
  tabOn: { borderBottomColor: color.primary },
  tabText: { fontSize: 15, color: color.textMuted, fontFamily: fonts.bold },
  tabTextOn: { color: color.primary },
  count: {
    borderRadius: radius.md,
    paddingHorizontal: 7,
    paddingVertical: 1,
    backgroundColor: color.neutralSoft,
  },
  countOn: { backgroundColor: color.successSoft },
  countText: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.bold },
  meta: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  card: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    paddingVertical: 14,
    paddingHorizontal: space[4],
    gap: space[2],
    ...cardShadow,
  },
  cardPressed: { backgroundColor: color.rowHighlight },
  cardTop: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: space[2],
  },
  name: { flex: 1, fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  sub: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  areas: { flexDirection: 'row', gap: space[4] },
  areaValue: { color: color.text, fontFamily: fonts.bold },
  fabSpace: { height: 72 },
  fab: {
    position: 'absolute',
    right: space[4],
    height: 56,
    paddingHorizontal: space[5],
    borderRadius: radius.md,
    backgroundColor: color.primary,
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[2],
    shadowColor: color.scrimForest,
    shadowOpacity: 0.18,
    shadowRadius: 16,
    shadowOffset: { width: 0, height: 12 },
    elevation: 6,
  },
  fabPressed: { backgroundColor: color.primaryPressed },
  fabText: { fontSize: fontSize.body, color: color.textOnPrimary, fontFamily: fonts.bold },
});
