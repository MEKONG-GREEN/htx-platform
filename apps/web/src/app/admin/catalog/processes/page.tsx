import Link from 'next/link';
import {
  adminCatalogListCrops,
  adminCatalogListProcesses,
  adminCatalogListVarieties,
} from '@htx/api-client';
import { ENUMS, type ProcessStatus, vi } from '@htx/shared';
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
import { NewProcessForm } from './process-forms';
import { STATUS_TONE } from './status';

const t = vi.catalog.process;
const LIST = '/admin/catalog/processes';
const TEMPLATE = 'minmax(0,1.4fr) minmax(0,1.4fr) repeat(3,minmax(0,1fr)) 120px';

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/** FN-05 Quy trình canh tác mẫu: tab Đang dùng, Bản nháp, Đã đóng. */
export default async function ProcessesPage({
  searchParams,
}: PageProps<'/admin/catalog/processes'>) {
  const sp = await searchParams;
  const statusParam = one(sp.status);
  const status = (ENUMS.processStatus as readonly string[]).includes(statusParam ?? '')
    ? (statusParam as ProcessStatus)
    : 'active';
  const q = one(sp.q);
  const page = Math.max(1, Number(one(sp.page)) || 1);
  const isNew = one(sp.new) === '1';
  const [list, crops, varieties] = await Promise.all([
    load((o) => adminCatalogListProcesses({ status, q, page }, o)),
    isNew ? load((o) => adminCatalogListCrops(o)) : undefined,
    isNew ? load((o) => adminCatalogListVarieties({ pageSize: 100 }, o)) : undefined,
  ]);
  const base = { status, q, page: page > 1 ? page : undefined };
  const self = href(LIST, base);

  return (
    <>
      <PageTop title={t.title} />
      <Content>
        <Toolbar>
          <SearchBox placeholder={t.search} value={q} keep={{ status }} />
          {(['active', 'draft', 'closed'] as const).map((s) => (
            <TabLink key={s} href={href(LIST, { status: s, q })} on={status === s}>
              {vi.catalog.processStatus[s]} {list.counts[s]}
            </TabLink>
          ))}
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
              link={(p) => href(LIST, { status, q, page: p })}
            />
          }
        >
          {list.items.length === 0 ? <EmptyRow text={vi.common.empty} /> : null}
          {list.items.map((p) => (
            <Row key={p.id} template={TEMPLATE}>
              <Cell first>{p.code}</Cell>
              <Cell>{t.cropVariety(p.cropName, p.varietyName)}</Cell>
              <Cell>{p.stepCount}</Cell>
              <Cell>{p.publishedVersion ?? t.draftVersion}</Cell>
              <Cell>
                <Badge tone={STATUS_TONE[p.status]}>{vi.catalog.processStatus[p.status]}</Badge>
              </Cell>
              <ActionCell>
                <Link href={`${LIST}/${p.id}`} className="adm-link">
                  {vi.admin.edit}
                </Link>
              </ActionCell>
            </Row>
          ))}
        </Table>
      </Content>
      {isNew && crops && varieties ? (
        <Drawer title={t.titleNew} closeHref={self}>
          <NewProcessForm
            crops={crops.items.filter((c) => !c.hidden)}
            varieties={varieties.items.filter((v) => !v.hidden)}
            cancelHref={self}
          />
        </Drawer>
      ) : null}
    </>
  );
}
