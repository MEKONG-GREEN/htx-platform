import { router } from 'expo-router';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import type { HomeInfo, ModuleKey } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { fonts, LoadError, Loading } from '@/components/ui';
import { useHome, useWeatherDay } from '@/hooks/usePlatform';
import { useMyTasks, useTasks } from '@/hooks/useTask';
import { dayTitle, homeTiles, isoDay, moduleAccess, type Tile } from '@/logic/home';
import { taskBadge, taskRow } from '@/logic/task';

/**
 * Trang chủ HTX (FN-28): Quản lý HTX dùng artboard TrangChuDaiDien (lưới 4 cột), Cán bộ HTX dùng TrangChuGioiHan
 * (lưới 3 cột, nhãn "Chỉ xem"). "Việc của bạn" (G7, FN-25) hiện việc giao cho mình hoặc tổ mình; Quản lý HTX có thêm
 * "Việc cần xử lý" là việc đã gửi kết quả chờ duyệt.
 */
export default function TrangChu() {
  const home = useHome();
  if (home.isPending) return <Loading />;
  if (home.isError) return <LoadError onRetry={() => void home.refetch()} />;
  return home.data.role === 'manager' ? (
    <TrangChuDaiDien home={home.data} />
  ) : (
    <TrangChuGioiHan home={home.data} />
  );
}

const openModule = (m: ModuleKey) =>
  router.push({ pathname: '/m/[module]', params: { module: m } });

export function TrangChuDaiDien({ home }: { home: HomeInfo }) {
  const tiles = homeTiles(home.modules);
  const nav: ModuleKey[] = ['staff', 'task', 'sales', 'report'];
  return (
    <Shell home={home} nav={nav} accountLabel={vi.home.switchRole}>
      <ToReview home={home} />
      <MyTasks home={home} />
      <Grid tiles={tiles} columns={4} label={(m) => vi.home.tile[m]} profileViewOnly={false} />
    </Shell>
  );
}

export function TrangChuGioiHan({ home }: { home: HomeInfo }) {
  const tiles = homeTiles(home.modules);
  const enabled = home.modules.filter((m) => m.enabled).length;
  return (
    <Shell home={home} nav={tiles.slice(0, 3).map((t) => t.module)} accountLabel={vi.home.account}>
      <MyTasks home={home} />
      <Grid tiles={tiles} columns={3} label={(m) => vi.home.tileShort[m]} profileViewOnly />
      <View style={styles.note}>
        <Text style={styles.noteText}>{vi.home.limitedNote(enabled, home.htxName)}</Text>
      </View>
    </Shell>
  );
}

function Shell({
  home,
  nav,
  accountLabel,
  children,
}: {
  home: HomeInfo;
  nav: ModuleKey[];
  accountLabel: string;
  children: React.ReactNode;
}) {
  const now = new Date();
  const manager = home.role === 'manager';
  const sub = manager
    ? dayTitle(now)
    : `${dayTitle(now)} · ${home.fullName}${home.position ? `, ${vi.position[home.position]}` : ''}`;
  return (
    <SafeAreaView style={styles.safe} edges={['top']}>
      <ScrollView contentContainerStyle={{ paddingBottom: space[6] }}>
        <View style={styles.hero}>
          <View style={{ flex: 1, gap: 2 }}>
            <Text style={styles.heroDate}>{sub}</Text>
            <Text style={styles.heroName}>{home.htxName}</Text>
          </View>
          <Pressable
            accessibilityRole="button"
            onPress={() => router.push('/ChonVaiTro')}
            style={styles.heroAccount}
          >
            <Text style={styles.heroAccountText}>{accountLabel}</Text>
          </Pressable>
        </View>
        <View style={{ padding: space[4], gap: space[4] }}>
          <Weather />
          <Banners home={home} />
          {children}
        </View>
      </ScrollView>
      <View style={styles.nav}>
        <NavItem label={vi.home.navHome} active onPress={() => undefined} />
        {nav.map((m) => (
          <NavItem key={m} label={vi.home.tileShort[m]} onPress={() => openModule(m)} />
        ))}
      </View>
    </SafeAreaView>
  );
}

function NavItem({
  label,
  active = false,
  onPress,
}: {
  label: string;
  active?: boolean;
  onPress: () => void;
}) {
  return (
    <Pressable
      accessibilityRole="tab"
      accessibilityState={{ selected: active }}
      onPress={onPress}
      style={styles.navItem}
    >
      <View style={[styles.navMark, active && { backgroundColor: color.primary }]} />
      <Text style={[styles.navText, active && { color: color.primary }]} numberOfLines={1}>
        {label}
      </Text>
    </Pressable>
  );
}

const openTask = (id: string) => router.push({ pathname: '/ChiTietViec', params: { id } });

/** "Việc của bạn": việc giao cho mình hoặc tổ mình chưa duyệt, chưa hủy; hỏi lại mỗi 30 giây (G7-09). */
function MyTasks({ home }: { home: HomeInfo }) {
  const enabled = home.modules.some((m) => m.module === 'task' && m.enabled);
  const mine = useMyTasks(enabled);
  const items = mine.data?.items ?? [];
  if (!enabled || (home.role === 'manager' && items.length === 0)) return null;
  return (
    <View style={styles.tasks}>
      <View style={styles.tasksHead}>
        <Text style={styles.tasksTitle}>{vi.task.mine}</Text>
        {items.length > 0 ? (
          <Text style={styles.tasksCount}>{vi.task.toReviewCount(items.length)}</Text>
        ) : null}
      </View>
      {items.length === 0 ? <Text style={styles.weatherSub}>{vi.task.mineEmpty}</Text> : null}
      {items.slice(0, 5).map((t, i) => (
        <Pressable
          key={t.id}
          accessibilityRole="button"
          onPress={() => openTask(t.id)}
          style={styles.taskRow}
        >
          <Text style={styles.taskNo}>{i + 1}</Text>
          <View style={{ flex: 1, gap: 2 }}>
            <Text style={styles.weatherMain}>{t.title}</Text>
            <Text style={styles.weatherSub}>
              {taskRow(t)} · {taskBadge(t).text}
            </Text>
          </View>
        </Pressable>
      ))}
    </View>
  );
}

/** "Việc cần xử lý" (TrangChuDaiDien): việc đã gửi kết quả, chờ Quản lý HTX duyệt (FN-25 B5). */
function ToReview({ home }: { home: HomeInfo }) {
  const ok = moduleAccess(home, 'task') === 'ok';
  const list = useTasks('', 'active', ok);
  const items = (list.data?.items ?? []).filter((t) => t.status === 'submitted');
  if (!ok || items.length === 0) return null;
  return (
    <View style={styles.tasks}>
      <View style={styles.tasksHead}>
        <Text style={styles.tasksTitle}>{vi.task.toReview}</Text>
        <Text style={styles.tasksCount}>{vi.task.toReviewCount(items.length)}</Text>
      </View>
      {items.slice(0, 5).map((t, i) => (
        <Pressable
          key={t.id}
          accessibilityRole="button"
          onPress={() => openTask(t.id)}
          style={styles.taskRow}
        >
          <Text style={styles.taskNo}>{i + 1}</Text>
          <View style={{ flex: 1, gap: 2 }}>
            <Text style={styles.weatherMain}>{t.title}</Text>
            <Text style={styles.weatherSub}>{vi.task.toReviewSub(t.recipientName)}</Text>
          </View>
        </Pressable>
      ))}
    </View>
  );
}

/** Thời tiết đầu trang (FN-28 B1) → bấm mở LichThoiTiet (FN-29). */
function Weather() {
  const today = isoDay(new Date());
  const day = useWeatherDay(today);
  const hour = Number(
    new Intl.DateTimeFormat('en-GB', {
      hour: '2-digit',
      hour12: false,
      timeZone: 'Asia/Ho_Chi_Minh',
    }).format(new Date()),
  );
  const d = day.data;
  const part = d ? (d.parts[hour < 12 ? 0 : hour < 18 ? 1 : 2] ?? d.parts[0]) : undefined;
  const chance = d ? Math.max(0, ...d.parts.map((p) => p.rainChancePct)) : 0;
  return (
    <Pressable
      accessibilityRole="button"
      onPress={() => router.push('/LichThoiTiet')}
      style={styles.weather}
    >
      {d && part ? (
        <>
          <Text style={styles.temp}>{part.tempC}°</Text>
          <View style={{ flex: 1, gap: 2 }}>
            <Text style={styles.weatherMain}>
              {d.summary} · {vi.home.rainChance(chance)}
            </Text>
            <Text style={styles.weatherSub}>
              {vi.home.tempHiLo(d.tempMaxC, d.tempMinC)} ·{' '}
              {vi.home.wind(part.windKmh, part.windDir)}
            </Text>
          </View>
        </>
      ) : (
        <Text style={styles.weatherSub}>
          {day.error && 'code' in day.error && day.error.code === 'HQ_LOCATION_REQUIRED'
            ? vi.home.noLocation
            : vi.home.weatherOff}
        </Text>
      )}
    </Pressable>
  );
}

/** Nhắc đồng ý điều khoản và khai báo hồ sơ (FN-12 B1, B5). */
function Banners({ home }: { home: HomeInfo }) {
  const manager = home.role === 'manager';
  if (!home.termsAccepted) {
    return manager ? (
      <Banner
        text={vi.home.termsBanner}
        action={vi.home.termsAction}
        onPress={() => router.push('/DieuKhoan')}
      />
    ) : (
      <Banner text={vi.terms.waitManager} />
    );
  }
  if (!home.declared && manager) {
    return (
      <Banner
        text={vi.home.declareBanner}
        action={vi.home.declareAction}
        onPress={() => router.push('/KhaiBaoHTX')}
      />
    );
  }
  return null;
}

function Banner({
  text,
  action,
  onPress,
}: {
  text: string;
  action?: string;
  onPress?: () => void;
}) {
  return (
    <View style={styles.banner}>
      <Text style={[styles.noteText, { flex: 1, color: color.warning }]}>{text}</Text>
      {action && onPress ? (
        <Pressable accessibilityRole="button" onPress={onPress} style={styles.bannerBtn}>
          <Text style={styles.bannerBtnText}>{action}</Text>
        </Pressable>
      ) : null}
    </View>
  );
}

function Grid({
  tiles,
  columns,
  label,
  profileViewOnly,
}: {
  tiles: Tile[];
  columns: 3 | 4;
  label: (m: ModuleKey) => string;
  profileViewOnly: boolean;
}) {
  const width = `${100 / columns - 2}%` as const;
  return (
    <View style={styles.grid}>
      {tiles.map((t) => (
        <Pressable
          key={t.module}
          accessibilityRole="button"
          onPress={() => openModule(t.module)}
          style={[styles.tile, { width }]}
        >
          {t.viewOnly ? <Text style={styles.viewOnly}>{vi.home.viewOnly}</Text> : null}
          <View style={styles.tileIcon} />
          <Text style={styles.tileText}>{label(t.module)}</Text>
        </Pressable>
      ))}
      <Pressable
        accessibilityRole="button"
        onPress={() => router.push('/HoSoHTX')}
        style={[styles.tile, { width }]}
      >
        {profileViewOnly ? <Text style={styles.viewOnly}>{vi.home.viewOnly}</Text> : null}
        <View style={styles.tileIcon} />
        <Text style={styles.tileText}>{vi.home.profileTile}</Text>
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: color.background },
  hero: {
    minHeight: 150,
    backgroundColor: color.sidebar,
    padding: space[4],
    flexDirection: 'row',
    alignItems: 'flex-end',
    gap: space[2],
  },
  heroDate: { color: color.sidebarText, fontSize: fontSize.small, fontFamily: fonts.regular },
  heroName: { color: color.textOnPrimary, fontSize: 21, fontFamily: fonts.heavy },
  heroAccount: {
    minHeight: size.touchTarget,
    justifyContent: 'center',
    paddingHorizontal: space[3],
    borderRadius: radius.pill,
    borderWidth: 1,
    borderColor: color.sidebarMuted,
  },
  heroAccountText: { color: color.textOnPrimary, fontSize: fontSize.small, fontFamily: fonts.bold },
  weather: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    padding: space[4],
    minHeight: 72,
  },
  temp: { fontSize: 44, color: color.text, fontFamily: fonts.heavy },
  weatherMain: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  weatherSub: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  banner: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[2],
    backgroundColor: color.warningSoft,
    borderRadius: radius.md,
    padding: space[3],
  },
  bannerBtn: { minHeight: size.touchTarget, justifyContent: 'center', paddingHorizontal: space[2] },
  bannerBtnText: { color: color.primary, fontSize: fontSize.small, fontFamily: fonts.bold },
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: space[2] },
  tasks: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    padding: space[3],
    gap: space[2],
  },
  tasksHead: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  tasksTitle: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.heavy },
  tasksCount: { fontSize: fontSize.small, color: color.danger, fontFamily: fonts.bold },
  taskRow: {
    flexDirection: 'row',
    gap: space[3],
    alignItems: 'center',
    minHeight: size.touchTarget,
  },
  taskNo: {
    width: 24,
    textAlign: 'center',
    fontSize: fontSize.small,
    color: color.primary,
    fontFamily: fonts.bold,
  },
  tile: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    padding: space[2],
    minHeight: 96,
    alignItems: 'center',
    justifyContent: 'center',
    gap: space[2],
  },
  tileIcon: { width: 32, height: 32, borderRadius: radius.md, backgroundColor: color.primarySoft },
  tileText: {
    fontSize: fontSize.caption,
    color: color.text,
    fontFamily: fonts.bold,
    textAlign: 'center',
  },
  viewOnly: {
    position: 'absolute',
    top: 4,
    right: 4,
    fontSize: 11,
    color: color.textMuted,
    backgroundColor: color.neutralSoft,
    borderRadius: radius.sm,
    paddingHorizontal: 4,
    fontFamily: fonts.bold,
  },
  note: { backgroundColor: color.primarySoft, borderRadius: radius.md, padding: space[3] },
  noteText: { fontSize: fontSize.small, color: color.primary, fontFamily: fonts.regular },
  nav: {
    height: 72,
    flexDirection: 'row',
    backgroundColor: color.surface,
    borderTopWidth: 1,
    borderTopColor: color.divider,
  },
  navItem: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 4 },
  navMark: { width: 24, height: 4, borderRadius: radius.pill, backgroundColor: 'transparent' },
  navText: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.bold },
});
