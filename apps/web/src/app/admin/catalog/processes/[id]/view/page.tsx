import Link from 'next/link';
import { notFound } from 'next/navigation';
import { ApiClientError, adminCatalogGetProcess } from '@htx/api-client';
import { vi } from '@htx/shared';
import { Content } from '@/components/admin/ui';
import { PageTop } from '@/components/admin/page-top';
import { load } from '@/lib/admin';
import { ProcessView, inUseVersion } from '../../process-view';

const t = vi.catalog.process;
const LIST = '/admin/catalog/processes';

/** Số bản trong ?v=; sai dạng thì bỏ qua (xem bản mặc định). */
function versionParam(v: string | string[] | undefined): number | undefined {
  const s = Array.isArray(v) ? v[0] : v;
  if (!s || !/^\d+$/.test(s)) return undefined;
  const n = Number(s);
  return n >= 1 ? n : undefined;
}

async function getProcess(id: string, version?: number) {
  try {
    return await load((o) => adminCatalogGetProcess(id, version ? { version } : undefined, o));
  } catch (err) {
    if (err instanceof ApiClientError && err.status === 404) notFound();
    throw err;
  }
}

/** Xem chi tiết quy trình (chỉ đọc). Mặc định là bản HTX đang dùng; chưa phát hành bản nào thì là bản nháp. */
export default async function ProcessViewPage({
  params,
  searchParams,
}: PageProps<'/admin/catalog/processes/[id]/view'>) {
  const { id } = await params;
  const asked = versionParam((await searchParams).v);
  const latest = await getProcess(id);
  const want = asked ?? inUseVersion(latest) ?? latest.version;
  const p = want === latest.version ? latest : await getProcess(id, want);

  return (
    <>
      <PageTop
        title={t.viewTitle(p.name)}
        crumb={[vi.admin.crumbCatalog, { label: t.title, href: LIST }]}
      />
      <Content>
        <div className="flex items-center gap-3">
          <Link href={LIST} className="adm-link flex-1 text-[13px]">
            {t.back}
          </Link>
          {p.status === 'closed' ? null : (
            <Link href={`${LIST}/${p.id}`} className="adm-btn">
              {t.editProcess}
            </Link>
          )}
        </div>
        <ProcessView p={p} self={`${LIST}/${p.id}/view`} />
      </Content>
    </>
  );
}
