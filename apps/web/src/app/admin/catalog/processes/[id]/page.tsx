import Link from 'next/link';
import { notFound } from 'next/navigation';
import {
  ApiClientError,
  adminCatalogGetProcess,
  adminCatalogListMachineTypes,
  adminCatalogListMaterials,
} from '@htx/api-client';
import { isMaterialGroupAllowed, vi } from '@htx/shared';
import { Content, Toast } from '@/components/admin/ui';
import { PageTop } from '@/components/admin/page-top';
import { dangerButton } from '@/components/admin/form';
import { load } from '@/lib/admin';
import { closeProcess } from '../actions';
import { SopEditor } from '../sop-editor';

const t = vi.catalog.process;

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/** Đọc hết danh mục đang hiện (API phân trang tối đa 100 dòng). */
async function all<T>(
  fetch: (page: number) => Promise<{ items: T[]; total: number; pageSize: number }>,
): Promise<T[]> {
  const out: T[] = [];
  for (let page = 1; ; page++) {
    const res = await fetch(page);
    out.push(...res.items);
    if (out.length >= res.total || res.items.length === 0) return out;
  }
}

/** Trình sửa quy trình theo Thư viện SOP: giai đoạn, việc của bản mới nhất; phát hành, hủy bản nháp, ngừng áp dụng. */
export default async function ProcessPage({
  params,
  searchParams,
}: PageProps<'/admin/catalog/processes/[id]'>) {
  const { id } = await params;
  const sp = await searchParams;
  const self = `/admin/catalog/processes/${id}`;
  let p;
  try {
    p = await load((o) => adminCatalogGetProcess(id, undefined, o));
  } catch (err) {
    if (err instanceof ApiClientError && err.status === 404) notFound();
    throw err;
  }
  const [materials, machines] = await Promise.all([
    all((page) => load((o) => adminCatalogListMaterials({ page, pageSize: 100 }, o))),
    // Việc trong quy trình chỉ chọn loại máy cùng lĩnh vực (quy trình vật nuôi → máy Chăn nuôi).
    all((page) =>
      load((o) => adminCatalogListMachineTypes({ domain: p.domain, page, pageSize: 100 }, o)),
    ),
  ]);

  const done = one(sp.done);
  const toast =
    done === 'created'
      ? { title: t.doneCreated(p.name), next: [t.doneCreatedNext] }
      : done === 'discarded'
        ? { title: t.doneDiscarded }
        : done === 'closed'
          ? { title: t.doneClosed(p.name) }
          : undefined;
  const nextVersion = p.published ? p.version + 1 : p.version;

  return (
    <>
      <PageTop
        title={
          p.versions.some((v) => v.published)
            ? t.editTitle(p.name, nextVersion)
            : t.newTitle(p.name)
        }
        crumb={[vi.admin.crumbCatalog, { label: t.title, href: '/admin/catalog/processes' }]}
      />
      <Content>
        <div className="flex items-center gap-3">
          <Link href="/admin/catalog/processes" className="adm-link flex-1 text-[13px]">
            {t.back}
          </Link>
          {p.status === 'active' ? (
            <form action={closeProcess}>
              <input type="hidden" name="id" value={p.id} />
              <button className={dangerButton} title={t.closeNote}>
                {t.closeProcess}
              </button>
            </form>
          ) : null}
        </div>
        <SopEditor
          key={`${p.version}-${p.published}-${p.status}`}
          initial={p}
          // Vật tư gợi ý theo lĩnh vực: Thức ăn, Vắc-xin/Thuốc chỉ cho quy trình vật nuôi.
          materials={materials.filter(
            (m) => !m.hidden && isMaterialGroupAllowed(p.domain, m.group),
          )}
          machines={machines.filter((m) => !m.hidden && m.domain === p.domain)}
        />
      </Content>
      {toast ? <Toast {...toast} closeHref={self} /> : null}
    </>
  );
}
