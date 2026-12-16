import Link from 'next/link';
import {
  adminDataFeedback,
  adminCatalogListCrops,
  adminCatalogListLivestock,
  adminCatalogListLivestockBreeds,
  adminCatalogListProcesses,
  adminCatalogListVarieties,
} from '@htx/api-client';
import { ENUMS, type ProcessStatus, formatDate, vi } from '@htx/shared';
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
import { markFeedbackSeen } from './actions';
import { NewProcessForm } from './process-forms';
import { STATUS_TONE } from './status';

const t = vi.catalog.process;
const LIST = '/admin/catalog/processes';
const TEMPLATE =
  'minmax(0,.9fr) minmax(0,.9fr) minmax(0,1.8fr) minmax(0,1.1fr) minmax(0,.8fr) minmax(0,.9fr) minmax(0,1fr) 90px';

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/** FN-05 Quy trình canh tác mẫu theo Thư viện SOP: tab Đang dùng, Bản nháp, Đã đóng, Góp ý. */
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
  if (statusParam === 'feedback') return <Feedback page={Math.max(1, Number(one(sp.page)) || 1)} />;
  const [list, crops, varieties, livestock, breeds, feedback] = await Promise.all([
    load((o) => adminCatalogListProcesses({ status, q, page }, o)),
    isNew ? load((o) => adminCatalogListCrops(o)) : undefined,
    isNew ? load((o) => adminCatalogListVarieties({ pageSize: 100 }, o)) : undefined,
    isNew ? load((o) => adminCatalogListLivestock(o)) : undefined,
    isNew ? load((o) => adminCatalogListLivestockBreeds({ pageSize: 100 }, o)) : undefined,
    load((o) => adminDataFeedback({ pageSize: 1 }, o)),
  ]);
  const base = { status, q, page: page > 1 ? page : undefined };
  const self = href(LIST, base);
  const done = one(sp.done);
  const doneName = one(sp.name) ?? '';
  const toast =
    done === 'deleted'
      ? { title: t.doneDeleted(doneName) }
      : done === 'published'
        ? {
            title: t.donePublished(doneName, Number(one(sp.v)) || 1),
            next: [t.donePublishedNext],
          }
        : undefined;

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
          <TabLink href={href(LIST, { status: 'feedback' })} on={false}>
            {vi.adminData.tabFeedback} {feedback.newCount}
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
              link={(p) => href(LIST, { status, q, page: p })}
            />
          }
        >
          {list.items.length === 0 ? <EmptyRow text={vi.common.empty} /> : null}
          {list.items.map((p) => (
            <Row key={p.id} template={TEMPLATE} clickable>
              <Cell>
                {p.domain === 'livestock' ? p.livestockName : p.cropName}
                <small className="block text-xs font-normal text-text-muted">
                  {vi.catalog.processDomain[p.domain]}
                </small>
              </Cell>
              <Cell>
                {(p.varietyName ?? p.livestockBreedName) ? (
                  <b>{p.varietyName ?? p.livestockBreedName}</b>
                ) : (
                  <span className="text-text-muted">{t.general}</span>
                )}
              </Cell>
              <Cell first>
                <Link
                  href={`${LIST}/${p.id}/view`}
                  aria-label={t.viewOpen(p.name)}
                  className="after:absolute after:inset-0 after:content-['']"
                >
                  {p.name}
                </Link>
                <small className="block text-xs font-normal text-text-muted">{p.code}</small>
              </Cell>
              <Cell>{p.anchorName}</Cell>
              <Cell>{t.versionCell(p.publishedVersion)}</Cell>
              <Cell>{t.structure(p.stageCount, p.stepCount)}</Cell>
              <Cell>
                <Badge tone={STATUS_TONE[p.status]}>{vi.catalog.processStatus[p.status]}</Badge>
              </Cell>
              <ActionCell>
                <Link href={`${LIST}/${p.id}/view`} className="adm-link">
                  {vi.admin.view}
                </Link>
                <Link href={`${LIST}/${p.id}`} className="adm-link">
                  {vi.admin.edit}
                </Link>
              </ActionCell>
            </Row>
          ))}
        </Table>
      </Content>
      {toast ? <Toast {...toast} closeHref={self} /> : null}
      {isNew && crops && varieties && livestock && breeds ? (
        <Drawer title={t.titleNew} closeHref={self}>
          <NewProcessForm
            crops={crops.items.filter((c) => !c.hidden)}
            varieties={varieties.items.filter((v) => !v.hidden)}
            livestock={livestock.items.filter((l) => !l.hidden)}
            breeds={breeds.items.filter((b) => !b.hidden)}
            cancelHref={self}
          />
        </Drawer>
      ) : null}
    </>
  );
}

const f = vi.adminData;
const F_TEMPLATE =
  'minmax(0,2.4fr) minmax(0,1fr) minmax(0,1fr) minmax(0,1.1fr) minmax(0,.8fr) minmax(0,.8fr) 150px';

/** Tab "Góp ý" ở Quy trình canh tác (G8-13, góp ý gửi từ ChonQuyTrinh trên app): mới nhất trước, Mới/Đã xem. */
async function Feedback({ page }: { page: number }) {
  const list = await load((o) => adminDataFeedback({ page }, o));
  const pageSize = 20;
  return (
    <>
      <PageTop title={t.title} />
      <Content>
        <Toolbar>
          {(['active', 'draft', 'closed'] as const).map((s) => (
            <TabLink key={s} href={href(LIST, { status: s })} on={false}>
              {vi.catalog.processStatus[s]}
            </TabLink>
          ))}
          <TabLink href={href(LIST, { status: 'feedback' })} on>
            {f.tabFeedback} {list.newCount}
          </TabLink>
        </Toolbar>
        <Table
          cols={f.feedbackCols}
          template={F_TEMPLATE}
          footer={
            <Pager
              page={page}
              pageSize={pageSize}
              total={list.total}
              link={(p) => href(LIST, { status: 'feedback', page: p })}
            />
          }
        >
          {list.items.length === 0 ? <EmptyRow text={vi.common.empty} /> : null}
          {list.items.map((x) => (
            <Row key={x.id} template={F_TEMPLATE} highlight={x.status === 'new'}>
              <Cell first>{x.content}</Cell>
              <Cell>{x.senderName}</Cell>
              <Cell>{x.htxName}</Cell>
              <Cell>{f.feedbackProcess(x.processCode, x.processVersion)}</Cell>
              <Cell>{formatDate(x.createdAt)}</Cell>
              <Cell>
                <Badge tone={x.status === 'new' ? 'info' : 'neu'}>
                  {x.status === 'new' ? f.feedbackNew : f.feedbackSeen}
                </Badge>
              </Cell>
              <ActionCell>
                {x.status === 'new' ? (
                  <form action={markFeedbackSeen}>
                    <input type="hidden" name="id" value={x.id} />
                    <input type="hidden" name="page" value={page > 1 ? page : ''} />
                    <button className="adm-link cursor-pointer">{f.feedbackMark}</button>
                  </form>
                ) : (
                  <span />
                )}
              </ActionCell>
            </Row>
          ))}
        </Table>
      </Content>
    </>
  );
}
