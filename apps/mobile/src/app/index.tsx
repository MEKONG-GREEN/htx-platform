import { Redirect } from 'expo-router';
import { useEffect, useState } from 'react';
import { Loading } from '@/components/ui';
import { loadSession } from '@/lib/session';

type Target = '/Main' | '/DoiMatKhau' | '/ChonVaiTro' | '/TrangChu';

/** Mở app: chưa đăng nhập → Main; mật khẩu tạm → DoiMatKhau (FN-09 AC-03); chưa chọn vai trò → ChonVaiTro. */
export default function Index() {
  const [target, setTarget] = useState<Target | null>(null);

  useEffect(() => {
    void loadSession().then((s) => {
      if (!s) setTarget('/Main');
      else if (s.user.mustChangePassword) setTarget('/DoiMatKhau');
      else if (!s.roleChosen || !s.htxId) setTarget('/ChonVaiTro');
      else setTarget('/TrangChu');
    });
  }, []);

  return target ? <Redirect href={target} /> : <Loading />;
}
