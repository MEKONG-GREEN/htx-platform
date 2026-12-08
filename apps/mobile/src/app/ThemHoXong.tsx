import { router, useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import { DoneView } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useStaffList } from '@/hooks/useStaff';

/** Lưu hồ sơ cán bộ xong. Không gửi tin nhắn xác nhận (G5-20, chỉ email, không SMS). */
export default function ThemHoXong() {
  const { name, edited } = useLocalSearchParams<{ name: string; edited?: string }>();
  const home = useHome();
  const list = useStaffList({ q: '', status: 'active', hamlet: null });
  const n = list.data?.activeCount ?? 0;
  return (
    <DoneView
      bar={vi.staff.doneBar}
      title={edited ? vi.staff.doneEditTitle(name) : vi.staff.doneTitle(name)}
      sub={home.data ? vi.staff.doneSub(home.data.htxName, n) : undefined}
      next={[...vi.staff.doneNext]}
      primary={{ title: vi.staff.toList, onPress: () => router.replace('/HoXaVien') }}
      secondary={
        edited
          ? undefined
          : { title: vi.staff.addAnother, onPress: () => router.replace('/ThemHo') }
      }
    />
  );
}
