import { router } from 'expo-router';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { formatArea, formatDate, formatNumber, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import {
  AppBar,
  Card,
  Empty,
  fonts,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
} from '@/components/ui';
import { useLandHistory, useProfile } from '@/hooks/usePlatform';
import { parseArea } from '@/logic/area';

/** Artboard HoSoHTX (FN-12 B6). Nút "Sửa" chỉ hiện với Quản lý HTX (BR-02, AC-03). */
export default function HoSoHTX() {
  const profile = useProfile();
  const history = useLandHistory();
  if (profile.isPending) return <Loading />;
  if (profile.isError) return <LoadError onRetry={() => void profile.refetch()} />;
  const p = profile.data;
  const total = parseArea(p.totalAreaHa) ?? 0n;
  const pct = (a: string) => (total > 0n ? Number(((parseArea(a) ?? 0n) * 100n) / total) : 0);

  return (
    <Screen
      bar={
        <AppBar
          title={vi.profile.title}
          sub={vi.profile.sub(p.registrationNo ?? '', formatDate(p.createdAt))}
          right={
            p.canEdit ? (
              <Pressable
                accessibilityRole="button"
                onPress={() => router.push('/KhaiBaoHTX')}
                style={styles.edit}
              >
                <Text style={styles.editText}>{vi.profile.edit}</Text>
              </Pressable>
            ) : null
          }
        />
      }
    >
      {!p.declaredAt ? (
        <Card>
          <Empty text={vi.profile.notDeclared} />
          {p.canEdit ? (
            <Button title={vi.profile.declareNow} onPress={() => router.push('/KhaiBaoHTX')} />
          ) : null}
        </Card>
      ) : null}
      <Card style={{ gap: space[2] }}>
        <Text style={styles.name}>{p.name}</Text>
        <Text style={styles.muted}>{p.address}</Text>
        {p.representative ? (
          <View style={styles.rep}>
            <View style={styles.avatar}>
              <Text style={styles.avatarText}>
                {p.representative.trim().split(/\s+/).at(-1)?.charAt(0) ?? ''}
              </Text>
            </View>
            <View style={{ flex: 1 }}>
              <Text style={styles.strong}>{p.representative}</Text>
              <Text style={styles.muted}>
                {vi.profile.representativeLine(p.representativePhone ?? '')}
              </Text>
            </View>
          </View>
        ) : null}
      </Card>
      <View style={{ flexDirection: 'row', gap: space[2] }}>
        <Stat value={formatArea(p.totalAreaHa)} label={vi.profile.totalArea} />
        <Stat
          value={
            p.householdCount != null ? vi.profile.householdsValue(p.householdCount) : vi.admin.none
          }
          label={vi.profile.households}
        />
      </View>
      <Card>
        <SectionLabel text={`${vi.profile.areaByType} (${vi.declare.ha})`} />
        {p.landAreas.length === 0 ? <Empty /> : null}
        {p.landAreas.map((a) => (
          <View key={a.landTypeId} style={{ gap: 4 }}>
            <View style={{ flexDirection: 'row', justifyContent: 'space-between' }}>
              <Text style={styles.strong}>{a.landTypeName}</Text>
              <Text style={styles.strong}>{formatNumber(a.areaHa)}</Text>
            </View>
            <View style={styles.track}>
              <View style={[styles.fill, { width: `${pct(a.areaHa)}%` }]} />
            </View>
          </View>
        ))}
      </Card>
      <Pressable
        accessibilityRole="button"
        onPress={() => router.push('/ThuaDat')}
        style={styles.row}
      >
        <Text style={[styles.strong, { flex: 1 }]}>{vi.profile.parcels}</Text>
        <Text style={styles.muted}>{vi.profile.parcelCount(p.parcelCount)} ›</Text>
      </Pressable>
      <Pressable
        accessibilityRole="button"
        onPress={() => router.push('/ThongKeVu')}
        style={styles.row}
      >
        <Text style={[styles.strong, { flex: 1 }]}>{vi.report.menu.stats.title}</Text>
        <Text style={styles.muted}>{vi.report.menu.stats.sub} ›</Text>
      </Pressable>
      <Card style={{ gap: space[2] }}>
        <SectionLabel text={vi.profile.history} />
        {history.isPending ? <Loading /> : null}
        {history.isError ? <LoadError onRetry={() => void history.refetch()} /> : null}
        {history.data?.length === 0 ? <Empty /> : null}
        {history.data?.map((h) => (
          <View key={h.id} style={styles.hist}>
            <Text style={styles.strong}>{formatArea(h.totalHa)}</Text>
            <Text style={styles.muted}>
              {vi.profile.historyItem(formatDate(h.effectiveOn), h.createdByName)}
            </Text>
            <Text style={styles.muted}>
              {h.items.map((i) => `${i.landTypeName} ${formatNumber(i.areaHa)}`).join(' · ')}
            </Text>
          </View>
        ))}
      </Card>
    </Screen>
  );
}

function Stat({ value, label }: { value: string; label: string }) {
  return (
    <Card style={{ flex: 1, gap: 2 }}>
      <Text style={styles.stat}>{value}</Text>
      <Text style={styles.muted}>{label}</Text>
    </Card>
  );
}

const styles = StyleSheet.create({
  edit: { minHeight: size.touchTarget, justifyContent: 'center', paddingHorizontal: space[3] },
  editText: { color: color.primary, fontSize: fontSize.body, fontFamily: fonts.bold },
  name: { fontSize: fontSize.title, color: color.text, fontFamily: fonts.heavy },
  muted: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  strong: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  rep: { flexDirection: 'row', gap: space[3], alignItems: 'center', paddingTop: space[2] },
  avatar: {
    width: 40,
    height: 40,
    borderRadius: radius.pill,
    backgroundColor: color.primarySoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  avatarText: { color: color.primary, fontSize: fontSize.body, fontFamily: fonts.bold },
  stat: { fontSize: fontSize.title, color: color.text, fontFamily: fonts.heavy },
  track: {
    height: 8,
    borderRadius: radius.pill,
    backgroundColor: color.neutralSoft,
    overflow: 'hidden',
  },
  fill: { height: 8, borderRadius: radius.pill, backgroundColor: color.primary },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    minHeight: 56,
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    paddingHorizontal: space[4],
  },
  hist: { borderTopWidth: 1, borderTopColor: color.divider, paddingTop: space[2], gap: 2 },
});
