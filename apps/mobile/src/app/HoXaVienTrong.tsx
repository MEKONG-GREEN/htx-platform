import { router } from 'expo-router';
import { Pressable, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { s } from '@/components/production';
import { AppBar, GhostButton, Screen, Strip } from '@/components/ui';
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
      <View style={{ alignItems: 'center', gap: space[2], paddingVertical: space[6] }}>
        <Text style={s.strong}>{vi.staff.emptyTitle}</Text>
      </View>
      {write ? (
        <>
          <Pressable
            accessibilityRole="button"
            onPress={() => router.push('/ThemHo')}
            style={s.item}
          >
            <Text style={s.checkLabel}>{vi.staff.addOne}</Text>
            <Text style={s.muted}>{vi.staff.addOneSub}</Text>
          </Pressable>
          <View style={s.item}>
            <Text style={s.checkLabel}>{vi.staff.addPaper}</Text>
            <Text style={s.muted}>{vi.staff.noService}</Text>
          </View>
        </>
      ) : (
        <Strip text={vi.home.viewOnly} />
      )}
    </Screen>
  );
}
