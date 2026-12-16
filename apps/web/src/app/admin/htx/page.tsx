import Link from 'next/link';
import {
  type HtxSummary,
  adminCatalogListCommunes,
  adminCatalogListProvinces,
  adminHtxGet,
  adminHtxList,
} from '@htx/api-client';
import { MODULES, vi } from '@htx/shared';
import {
  ActionCell,
  Badge,
  Cell,
  Content,
  Drawer,
  EmptyRow,
  Pager,
  Row,
  SearchBox,
  Spacer,
  TabLink,
  Table,
  Toast,
  Toolbar,
} from '@/components/admin/ui';
import { PageTop } from '@/components/admin/page-top';
import { href, load } from '@/lib/admin';
import { WebSuaHTX, WebThemHTX } from './htx-form';

const t = vi.htxAdmin;
const LIST = '/admin/htx';
const TEMPLATE =
  'minmax(0,1.4fr) minmax(0,1fr) minmax(0,1.2fr) minmax(0,1fr) minmax(0,.8fr) minmax(0,1.1fr) 160px';

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/** Trạng thái theo thiết kế WebHTX: Ngừng / Chưa có người dùng (BR-05) / Hoạt động. */
function statusBadge(h: HtxSummary) {
  if (h.status !== 'active') return <Badge tone="neu">{t.inactive}</Badge>;
  if (h.userCount === 0) return <Badge tone="info">{t.noUsers}</Badge>;
  return <Badge tone="ok">{t.active}</Badge>;
}

/** Artboard WebHTX (FN-06 B1): danh sách HTX, lọc Tất cả / Đang hoạt động / Ngừng; thêm, sửa HTX trong drawer. */
export default async function WebHTX({ searchParams }: PageProps<'/admin/htx'>) {
  const sp = await searchParams;
  const statusParam = one(sp.status);
  const status = statusParam === 'active' || statusParam === 'inactive' ? statusParam : undefined;
  const q = one(sp.q);
  const page = Math.max(1, Number(one(sp.page)) || 1);
  const isNew = one(sp.new) === '1';
  const editId = one(sp.edit);
  // WebHTXXong: tạo xong quay về danh sách, dòng HTX mới ở đầu, tô sáng, kèm thông báo bước tiếp.
  // Sửa xong cũng về danh sách, tô dòng vừa sửa, báo "Đã lưu HTX …".
  const done = one(sp.done);
  const doneId = done === 'created' || done === 'saved' ? one(sp.id) : undefined;
  const [list, provinces, editing, doneHtx] = await Promise.all([
    load((o) => adminHtxList({ status, q, page }, o)),
    isNew || editId ? load((o) => adminCatalogListProvinces(o)) : Promise.resolve({ items: [] }),
    editId ? load((o) => adminHtxGet(editId, o)) : Promise.resolve(undefined),
    doneId ? load((o) => adminHtxGet(doneId, o)) : Promise.resolve(undefined),
  ]);
  const created = done === 'created' ? doneHtx : undefined;
  const saved = done === 'saved' ? doneHtx : undefined;
  const rows: HtxSummary[] = created
    ? [created, ...list.items.filter((h) => h.id !== created.id)]
    : list.items;
  const communes = editing?.provinceCode
    ? await load((o) => adminCatalogListCommunes(editing.provinceCode ?? '', o))
    : { items: [] };
  const base = { status, q, page: page > 1 ? page : undefined };
  const self = href(LIST, base);
  return (
    <>
      <PageTop title={t.title} crumb={vi.admin.navManage} />
      <Content>
        <Toolbar>
          <SearchBox placeholder={t.search} value={q} keep={{ status }} />
          <TabLink href={href(LIST, { q })} on={!status}>
            {vi.admin.all} {list.counts.all}
          </TabLink>
          <TabLink href={href(LIST, { q, status: 'active' })} on={status === 'active'}>
            {t.tabActive} {list.counts.active}
          </TabLink>
          <TabLink href={href(LIST, { q, status: 'inactive' })} on={status === 'inactive'}>
            {t.tabInactive} {list.counts.inactive}
          </TabLink>
          <Spacer />
          <Link href={href(LIST, { ...base, new: 1 })} className="adm-btn">
            {t.add}
          </Link>
        </Toolbar>
        <Table
          cols={t.cols}
          template={TEMPLATE}
          footer={
            <Pager
              page={list.page}
              pageSize={list.pageSize}
              total={list.total}
              link={(p) => href(LIST, { ...base, page: p })}
            />
          }
        >
          {rows.length === 0 ? <EmptyRow text={vi.common.empty} /> : null}
          {rows.map((h) => (
            <Row key={h.id} template={TEMPLATE} highlight={h.id === editId || h.id === doneHtx?.id}>
              <Cell first>{h.name}</Cell>
              <Cell>{h.registrationNo}</Cell>
              <Cell>{h.address}</Cell>
              <Cell>
                <span title={h.enabledModules.map((m) => vi.module[m]).join(', ')}>
                  {t.moduleCount(h.enabledModules.length, MODULES.length)}
                </span>
              </Cell>
              <Cell>{h.userCount}</Cell>
              <Cell>{statusBadge(h)}</Cell>
              <ActionCell>
                <Link href={`${LIST}/${h.id}?tab=overview`} className="adm-link">
                  {t.enter}
                </Link>
                <Link href={href(LIST, { ...base, edit: h.id })} className="adm-link">
                  {vi.admin.edit}
                </Link>
              </ActionCell>
            </Row>
          ))}
        </Table>
      </Content>
      {isNew ? (
        <Drawer title={t.titleNew} sub={t.sub} closeHref={self}>
          <WebThemHTX provinces={provinces.items} communes={[]} cancelHref={self} />
        </Drawer>
      ) : null}
      {created ? (
        <Toast
          title={t.doneCreated(created.name)}
          sub={t.doneCreatedSub(created.enabledModules.length, MODULES.length)}
          next={t.doneCreatedNext(created.enabledModules.length)}
          closeHref={self}
        />
      ) : null}
      {saved ? <Toast title={t.doneSaved(saved.name)} closeHref={self} /> : null}
      {editing ? (
        <Drawer title={t.editTitle(editing.name)} sub={t.sub} closeHref={self}>
          <WebSuaHTX
            key={editing.id}
            value={editing}
            provinces={provinces.items}
            communes={communes.items}
            cancelHref={self}
          />
        </Drawer>
      ) : null}
    </>
  );
}
