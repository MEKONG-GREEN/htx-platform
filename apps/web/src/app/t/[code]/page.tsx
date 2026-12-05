import { vi } from '@htx/shared';

/**
 * Trang công khai khi người mua quét QR trên bao bì. Không cần đăng nhập,
 * chỉ hiện dữ liệu đã công khai của lô. TODO: nối API truy xuất khi có module QR.
 */
export default async function TracePage({ params }: PageProps<'/t/[code]'>) {
  const { code } = await params;
  return (
    <main className="mx-auto flex w-full max-w-md flex-col gap-4 p-6">
      <p className="text-sm font-bold text-primary">{vi.app.name}</p>
      <h1 className="text-2xl font-extrabold tracking-tight">{vi.trace.title}</h1>
      <div className="rounded-lg bg-surface p-5 shadow-sm">
        <p className="text-sm text-text-muted">{vi.trace.lotCode}</p>
        <p className="text-lg font-bold">{code}</p>
        <p className="mt-3 text-text-muted">{vi.trace.notFound}</p>
      </div>
    </main>
  );
}
