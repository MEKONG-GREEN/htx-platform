import { router } from 'expo-router';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Icon, type IconName } from '@/components/icons';
import { AppBar, cardShadow, fonts, GhostButton, Screen, Strip } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useStaffList } from '@/hooks/useStaff';
import { canWrite } from '@/logic/production';

/** Chưa có hồ sơ cán bộ nào (FN-13, G5-18). "Chụp danh sách giấy" chưa có dịch vụ (Q-13). */
export default function HoXaVienTrong() {
  const home = useHome();
  const list = useStaffList({ q: '', status: null, hamlet: null });
  const declared = list.data?.declaredCount ?? null;
  const write = canWrite(home.data?.modules, 'staff');
  return (
    <Screen
      bar={
        <AppBar
          title={vi.staff.title}
          sub={declared === null ? vi.staff.entered(0) : vi.staff.declared(declared, 0)}
          onBack={() => router.replace('/TrangChu')}
        />
      }
      footer={<GhostButton title={vi.staff.later} onPress={() => router.replace('/TrangChu')} />}
    >
      <View style={styles.empty}>
        <View style={styles.emptyIcon}>
          <Icon name="people" size={44} strokeWidth={1.6} />
        </View>
        <Text style={styles.emptyTitle}>{vi.staff.emptyTitle}</Text>
        <Text style={styles.emptySub}>{vi.staff.emptySub}</Text>
      </View>
      {write ? (
        <>
          <Option
            icon="plus"
            title={vi.staff.addOne}
            sub={vi.staff.addOneSub}
            onPress={() => router.push('/ThemHo')}
          />
          <Option icon="camera" title={vi.staff.addPaper} sub={vi.staff.noService} />
        </>
      ) : (
        <Strip text={vi.home.viewOnly} />
      )}
    </Screen>
  );
}

/** Thẻ lựa chọn (.op): ô icon xanh, tiêu đề đậm, dòng phụ, mũi tên. Không có onPress thì tắt. */
function Option({
  icon,
  title,
  sub,
  onPress,
}: {
  icon: IconName;
  title: string;
  sub: string;
  onPress?: () => void;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled: !onPress }}
      disabled={!onPress}
      onPress={onPress}
      style={({ pressed }) => [styles.op, pressed && styles.opPressed]}
    >
      <View style={styles.opIcon}>
        <Icon name={icon} size={22} strokeWidth={icon === 'plus' ? 2 : 1.8} />
      </View>
      <View style={styles.opText}>
        <Text style={styles.opTitle}>{title}</Text>
        <Text style={styles.opSub}>{sub}</Text>
      </View>
      {onPress ? <Icon name="chevron" size={20} color={color.textMuted} /> : null}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  empty: {
    alignItems: 'center',
    gap: 10,
    paddingTop: 28,
    paddingBottom: space[2],
    paddingHorizontal: space[4],
  },
  emptyIcon: {
    width: 88,
    height: 88,
    borderRadius: radius.pill,
    backgroundColor: color.primarySoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  emptyTitle: {
    fontSize: 20,
    letterSpacing: -0.4,
    color: color.text,
    fontFamily: fonts.bold,
    textAlign: 'center',
  },
  emptySub: {
    maxWidth: 300,
    fontSize: 15,
    lineHeight: 22,
    color: color.textMuted,
    fontFamily: fonts.regular,
    textAlign: 'center',
  },
  op: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    minHeight: 64,
    paddingVertical: 10,
    paddingHorizontal: 14,
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    ...cardShadow,
  },
  opPressed: { backgroundColor: color.rowHighlight },
  opIcon: {
    width: 40,
    height: 40,
    borderRadius: radius.md,
    backgroundColor: color.primarySoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  opText: { flex: 1, gap: 2 },
  opTitle: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  opSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
});
