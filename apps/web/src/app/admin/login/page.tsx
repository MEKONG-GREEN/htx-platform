import Image from 'next/image';
import { vi } from '@htx/shared';
import { TEMP_EXPIRED_REASON } from '@/lib/session';
import { LoginForm } from './login-form';

/** Đăng nhập Admin: ảnh ruộng lúa phủ tối, logo Mekong Green trắng như màn đăng nhập mobile (thiết kế Main). */
export default async function LoginPage({ searchParams }: PageProps<'/admin/login'>) {
  // Bị đưa về từ màn đặt mật khẩu mới vì quá 30 phút sau khi đăng nhập bằng mật khẩu tạm.
  const { reason } = await searchParams;
  const notice = reason === TEMP_EXPIRED_REASON ? vi.newPassword.expired : undefined;
  return (
    <main className="flex min-h-screen flex-1">
      <section className="relative hidden flex-1 overflow-hidden lg:flex">
        <Image
          src="/images/hero-login.jpg"
          alt=""
          fill
          priority
          sizes="(min-width: 1024px) 60vw, 0px"
          className="object-cover"
        />
        <div className="absolute inset-0 bg-gradient-to-b from-scrim/55 to-scrim-forest/90" />
        <div className="relative z-10 flex flex-1 flex-col justify-between p-12 text-white">
          <Image src="/images/logo-white.png" alt={vi.main.brand} width={141} height={96} />
          <div className="max-w-2xl">
            <p className="mb-3 text-xs font-bold tracking-[0.15em]">{vi.main.eyebrow}</p>
            <h2 className="text-5xl leading-tight font-extrabold tracking-tight">
              {vi.auth.welcomeLead}
              <span className="whitespace-nowrap text-brand">{vi.auth.welcomeApp}</span>
            </h2>
            <p className="mt-4 text-lg leading-relaxed text-white/90">{vi.auth.adminLead}</p>
            <p className="mt-6 text-sm text-white/80">{vi.main.partner}</p>
          </div>
        </div>
      </section>
      <section className="flex w-full items-center justify-center bg-background p-8 lg:w-[520px] lg:flex-none">
        <div className="flex w-full max-w-[400px] flex-col items-center">
          <div className="relative mb-8 h-40 w-full overflow-hidden rounded-xl lg:hidden">
            <Image
              src="/images/hero-login.jpg"
              alt=""
              fill
              priority
              sizes="(max-width: 1023px) 400px, 0px"
              className="object-cover"
            />
            <div className="absolute inset-0 bg-gradient-to-b from-scrim/55 to-scrim-forest/90" />
          </div>
          <Image src="/images/logo.png" alt={vi.main.brand} width={177} height={120} priority />
          <p className="mt-8 text-xs font-bold tracking-[0.2em] text-primary">
            {vi.auth.adminEyebrow}
          </p>
          <h1 className="mt-2 text-center text-3xl font-extrabold tracking-tight">
            {vi.auth.adminTitle}
          </h1>
          <p className="mt-2 text-center text-sm text-text-muted">{vi.auth.adminSub}</p>
          <div className="mt-8 w-full rounded-xl border border-border bg-surface p-7 shadow-sm">
            <LoginForm notice={notice} />
          </div>
        </div>
      </section>
    </main>
  );
}
