import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import { ApiClientError, authMemberships } from '@htx/api-client';
import { MODULES, vi } from '@htx/shared';
import { ACCESS_COOKIE, authHeaders } from '@/lib/api';
import { logoutAction } from './login/actions';

export default async function AdminHome() {
  const token = (await cookies()).get(ACCESS_COOKIE)?.value;
  if (!token) redirect('/admin/login');

  let memberships;
  try {
    memberships = (await authMemberships(authHeaders(token))).data;
  } catch (err) {
    if (err instanceof ApiClientError && err.status === 401) redirect('/admin/login');
    throw err;
  }
  // Admin hệ thống không thuộc HTX nào: vào thẳng danh mục dùng chung.
  if (memberships.length === 0) redirect('/admin/catalog/seasons');

  return (
    <main className="mx-auto flex w-full max-w-4xl flex-col gap-6 p-8">
      <header className="flex items-center justify-between">
        <h1 className="text-2xl font-extrabold tracking-tight">{vi.auth.chooseHtx}</h1>
        <form action={logoutAction}>
          <button className="h-11 rounded-md border border-border px-4 font-bold text-text-muted">
            {vi.auth.signOut}
          </button>
        </form>
      </header>
      {memberships.length === 0 ? (
        <p className="text-text-muted">{vi.common.empty}</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {memberships.map((m) => (
            <li key={m.htxId} className="rounded-lg bg-surface p-5 shadow-sm">
              <p className="text-lg font-bold">{m.htxName}</p>
              <p className="text-sm text-text-muted">{vi.role[m.role]}</p>
              <ul className="mt-3 flex flex-wrap gap-2">
                {MODULES.filter((mod) => m.permissions[mod]).map((mod) => (
                  <li
                    key={mod}
                    className="rounded-md bg-primary-soft px-2 py-1 text-sm text-primary"
                  >
                    {vi.module[mod]} · {vi.permission[m.permissions[mod] ?? 'none']}
                  </li>
                ))}
              </ul>
            </li>
          ))}
        </ul>
      )}
    </main>
  );
}
