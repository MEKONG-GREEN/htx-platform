import Link from 'next/link';
import { adminCatalogListProvinces, adminHtxList } from '@htx/api-client';
import { MODULES, vi } from '@htx/shared';
import {
  ActionCell,
  Badge,
  Cell,
  Content,
  Drawer,
  EmptyRow,
  PageTop,
  Pager,
  Row,
  SearchBox,
  Spacer,
  TabLink,
  Table,
  Toolbar,
} from '@/components/admin/ui';
import { href, load } from '@/lib/admin';
import { WebThemHTX } from './htx-form';

const t = vi.htxAdmin;
const LIST = '/admin/htx';
const TEMPLATE =
  'minmax(0,1.5fr) minmax(0,.9fr) minmax(0,1.3fr) minmax(0,1.6fr) minmax(0,.9fr) minmax(0,1fr) 90px';

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/** FN-06 B1: danh sách HTX, lọc Tất cả / Đang hoạt động / Ngừng, thêm HTX trong drawer. */
/** Artboard WebHTX: danh sách HTX (FN-06 B1). */
export default async function WebHTX({ searchParams }: PageProps<'/admin/htx'>) {
  const sp = await searchParams;
  const statusParam = one(sp.status);
  const status = statusParam === 'active' || statusParam === 'inactive' ? statusParam : undefined;
  const q = one(sp.q);
  const page = Math.max(1, Number(one(sp.page)) || 1);
  const isNew = one(sp.new) === '1';
  const [list, provinces] = await Promise.all([
    load((o) => adminHtxList({ status, q, page }, o)),
    isNew ? load((o) => adminCatalogListProvinces(o)) : Promise.resolve({ items: [] }),
  ]);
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
          {list.items.length === 0 ? <EmptyRow text={vi.common.empty} /> : null}
          {list.items.map((h) => (
            <Row key={h.id} template={TEMPLATE}>
              <Cell first>{h.name}</Cell>
              <Cell>{h.registrationNo}</Cell>
              <Cell>{h.address}</Cell>
              <Cell>
                <span title={h.enabledModules.map((m) => vi.module[m]).join(', ')}>
                  {t.moduleCount(h.enabledModules.length, MODULES.length)} ·{' '}
                  {h.enabledModules.map((m) => vi.module[m]).join(', ')}
                </span>
              </Cell>
              <Cell>{h.userCount > 0 ? h.userCount : <Badge tone="info">{t.noUsers}</Badge>}</Cell>
              <Cell>
                <Badge tone={h.status === 'active' ? 'ok' : 'neu'}>
                  {h.status === 'active' ? t.active : t.inactive}
                </Badge>
              </Cell>
              <ActionCell>
                <Link href={`${LIST}/${h.id}`} className="adm-link">
                  {t.enter}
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
    </>
  );
}
