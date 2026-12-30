import Link from 'next/link';
import {
  type AdminLinkTab,
  type Link as HtxLink,
  adminHtxList,
  adminLinkGet,
  adminLinkList,
} from '@htx/api-client';
import { formatDate, linkShownTypes, vi } from '@htx/shared';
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
  type Tone,
  Toolbar,
} from '@/components/admin/ui';
import { PageTop } from '@/components/admin/page-top';
import { href, load } from '@/lib/admin';
import { NewLinkForm, ReviewLinkForm } from './link-forms';

const t = vi.linkAdmin;
const LIST = '/admin/links';
const TABS: AdminLinkTab[] = ['pending_admin', 'pending_owner', 'active', 'closed'];
const TEMPLATE =
  'minmax(0,1.2fr) minmax(0,1.2fr) minmax(0,1.6fr) minmax(0,.9fr) minmax(0,.9fr) minmax(0,1fr) 90px';

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

const vnDay = (at: string) => formatDate(at);
const types = (l: HtxLink) =>
  linkShownTypes(l)
    .map((d) => vi.link.dataType[d])
    .join(', ');
const duration = (l: HtxLink) =>
  l.status === 'active' && l.endsOn
    ? t.until(formatDate(l.endsOn).slice(3))
    : (vi.link.months[l.months] ?? '');
const tone = (l: HtxLink): Tone =>
  l.status === 'pending_admin'
    ? 'err'
    : l.status === 'active' || l.status === 'merged'
      ? 'ok'
      : 'neu';

/** Dòng gạch xám đầu drawer: ai gửi, ngày, HTX kia đồng ý hay từ chối ngày nào. */
function lastLine(l: HtxLink): string {
  const parts = [t.last(l.requestedByName ?? '', l.viewer.name, vnDay(l.requestedAt).slice(0, 5))];
  if (l.ownerDecidedAt && !l.byAdmin) {
    const ownerRejected = l.status === 'rejected' && !l.rejectedByAdmin;
    const text = ownerRejected ? t.ownerRejected : t.ownerOk;
    parts.push(text(l.owner.name, vnDay(l.ownerDecidedAt).slice(0, 5)));
  }
  return parts.join(' · ');
}

/** Toast sau khi lưu (WebLienKetXong). */
function toastFor(done: string | undefined, l: HtxLink | undefined) {
  if (!done || !l) return null;
  const v = l.viewer.name;
  const o = l.owner.name;
  const until = l.endsOn ? formatDate(l.endsOn) : '';
  if (done === 'approved' || done === 'created') {
    return {
      title: done === 'created' ? t.doneCreated(v, o) : t.doneApproved(v, o),
      sub: t.doneSub(types(l), until),
      next: [t.nextNotify, t.nextGrant(v, o), t.nextExpire],
    };
  }
  if (done === 'rejected') return { title: t.doneRejected(v, o), next: [t.nextNotify] };
  if (done === 'revoked')
    return { title: t.doneRevoked(v, o), next: [t.nextNotify, t.nextRevoked] };
  return null;
}

/**
 * WebLienKet (FN-27 B1): tab Chờ Admin duyệt / Chờ HTX đồng ý / Đang liên kết / Từ chối, thu hồi; tìm theo tên HTX.
 * Bấm "Duyệt" mở WebDuyetLienKet; "+ Tạo liên kết" mở WebTaoLienKet. Không xuất Excel (các danh sách Admin khác chưa có).
 */
export default async function WebLienKet({ searchParams }: PageProps<'/admin/links'>) {
  const sp = await searchParams;
  const tabParam = one(sp.tab);
  const tab: AdminLinkTab = TABS.includes(tabParam as AdminLinkTab)
    ? (tabParam as AdminLinkTab)
    : 'pending_admin';
  const q = one(sp.q);
  const page = Math.max(1, Number(one(sp.page)) || 1);
  const isNew = one(sp.new) === '1';
  const openId = one(sp.id);
  const done = one(sp.done);
  const did = one(sp.did);
  const [list, opened, doneLink, htx] = await Promise.all([
    load((o) => adminLinkList({ tab, q, page }, o)),
    openId ? load((o) => adminLinkGet(openId, o)) : Promise.resolve(undefined),
    did ? load((o) => adminLinkGet(did, o)) : Promise.resolve(undefined),
    isNew
      ? load((o) => adminHtxList({ status: 'active', pageSize: 100 }, o))
      : Promise.resolve(undefined),
  ]);
  const base = { tab, q, page: page > 1 ? page : undefined };
  const self = href(LIST, base);
  const c = list.counts;
  const count: Record<AdminLinkTab, number> = {
    pending_admin: c.pendingAdmin,
    pending_owner: c.pendingOwner,
    active: c.active,
    closed: c.closed,
  };
  const label: Record<AdminLinkTab, string> = {
    pending_admin: t.tabPendingAdmin,
    pending_owner: t.tabPendingOwner,
    active: t.tabActive,
    closed: t.tabClosed,
  };
  const toast = toastFor(done, doneLink);
  const htxOptions = (htx?.items ?? [])
    .filter((h) => h.enabledModules.includes('linking'))
    .map((h) => ({ value: h.id, label: h.name }));
  return (
    <>
      <PageTop title={t.title} crumb={vi.admin.navManage} />
      <Content>
        <Toolbar>
          <SearchBox placeholder={t.search} value={q} keep={{ tab }} />
          {TABS.map((k) => (
            <TabLink key={k} href={href(LIST, { q, tab: k })} on={tab === k}>
              {label[k]} {count[k]}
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
              link={(p) => href(LIST, { ...base, page: p })}
            />
          }
        >
          {list.items.length === 0 ? <EmptyRow text={vi.common.empty} /> : null}
          {list.items.map((l) => (
            <Row key={l.id} template={TEMPLATE} highlight={l.id === did || l.id === openId}>
              <Cell first>{l.viewer.name}</Cell>
              <Cell>{l.owner.name}</Cell>
              <Cell>
                {types(l)}
                {l.parentId ? ` · ${t.moreTag}` : ''}
              </Cell>
              <Cell>{duration(l)}</Cell>
              <Cell>{vnDay(l.requestedAt)}</Cell>
              <Cell>
                <Badge tone={tone(l)}>{vi.link.status[l.status]}</Badge>
              </Cell>
              <ActionCell>
                <Link href={href(LIST, { ...base, id: l.id })} className="adm-link">
                  {l.status === 'pending_admin' ? t.review : t.open}
                </Link>
              </ActionCell>
            </Row>
          ))}
        </Table>
      </Content>
      {toast ? <Toast {...toast} closeHref={self} /> : null}
      {isNew ? (
        <Drawer title={t.titleNew} sub={t.sub} closeHref={self}>
          <NewLinkForm htx={htxOptions} cancelHref={self} />
        </Drawer>
      ) : null}
      {opened ? (
        <Drawer
          title={
            opened.status === 'pending_admin'
              ? t.titleReview(opened.viewer.name, opened.owner.name)
              : t.titleView(opened.viewer.name, opened.owner.name)
          }
          sub={t.sub}
          closeHref={self}
        >
          <ReviewLinkForm key={opened.id} link={opened} last={lastLine(opened)} cancelHref={self} />
        </Drawer>
      ) : null}
    </>
  );
}
