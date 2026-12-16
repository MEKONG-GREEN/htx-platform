import Image from 'next/image';
import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import { parseSessionUser, vi } from '@htx/shared';
import { ACCESS_COOKIE } from '@/lib/api';
import { USER_COOKIE } from '@/lib/session';
import { NewPasswordForm } from './new-password-form';

/**
 * Đặt mật khẩu mới (artboard DoiMatKhau bản web): tài khoản vừa đăng nhập bằng mật khẩu tạm gửi qua email phải đặt
 * mật khẩu mới trước khi vào trang Admin (FN-09 AC-03). Chưa đăng nhập thì về trang đăng nhập; tài khoản không dùng
 * mật khẩu tạm thì về trang Admin (đổi mật khẩu thường cần mật khẩu hiện tại, không làm ở màn này). Chưa biết (cookie
 * cũ thiếu cờ này) thì vẫn cho vào, tránh chuyển trang vòng tròn: API vẫn kiểm.
 */
export default async function NewPasswordPage() {
  const jar = await cookies();
  if (!jar.has(ACCESS_COOKIE)) redirect('/admin/login');
  const user = parseSessionUser(jar.get(USER_COOKIE)?.value);
  if (user?.mustChangePassword === false) redirect('/admin');
  return (
    <main className="flex min-h-screen flex-1 items-center justify-center bg-background p-8">
      <div className="flex w-full max-w-[400px] flex-col items-center">
        <Image src="/images/logo.png" alt={vi.main.brand} width={177} height={120} priority />
        <h1 className="mt-8 text-center text-3xl font-extrabold tracking-tight">
          {vi.newPassword.title}
        </h1>
        <p className="mt-2 text-center text-sm text-text-muted">{vi.newPassword.strip}</p>
        <div className="mt-8 w-full rounded-xl border border-border bg-surface p-7 shadow-sm">
          <NewPasswordForm />
        </div>
      </div>
    </main>
  );
}
