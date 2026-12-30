import Link from 'next/link';
import {
  adminAccountsGet,
  adminAccountsList,
  adminCatalogListCommunes,
  adminCatalogListProvinces,
  adminDataHtxOverview,
  adminHtxGet,
  adminHtxList,
  adminLinkViewable,
} from '@htx/api-client';
import { MODULES, type ModuleKey, formatArea, vi } from '@htx/shared';
import { Activities, Bars, Kpis, Panel } from '@/components/admin/dash';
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
import { href, load, queryString } from '@/lib/admin';
import { WebSuaNguoiDung, WebThemNguoiDung } from '../../accounts/account-form';
import { modulesText, roleText, statusBadge } from '../../accounts/account-row';
import { otpEnabled } from '../../accounts/data';
import { WebSuaHTX } from '../htx-form';
import { HtxHead } from './htx-head';

const t = vi.htxAdmin;
const d = vi.adminData;
const a = vi.account;
const TEMPLATE =
  'minmax(0,1.3fr) minmax(0,.9fr) minmax(0,1.1fr) minmax(0,1.8fr) minmax(0,1.2fr) minmax(0,.9fr) 70px';

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/**
 * Trang một HTX theo thiết kế: thẻ đầu trang (WebHTXTongQuan) và 3 tab Tổng quan, Người dùng (WebHTXChiTiet, FN-07),
 * Module (mở drawer WebSuaHTX). Tạo HTX xong về danh sách (WebHTXXong).
 */
export default async function WebHTXChiTiet({
  params,
  searchParams,
}: PageProps<'/admin/htx/[id]'>) {
  const { id } = await params;
  const sp = await searchParams;
  const tabParam = one(sp.tab);
  const tab = tabParam === 'profile' || tabParam === 'overview' ? tabParam : undefined;
  const statusParam = one(sp.status);
  const status = statusParam === 'active' || statusParam === 'inactive' ? statusParam : undefined;
  const page = Math.max(1, Number(one(sp.page)) || 1);
  const editHtx = one(sp.edit) === 'htx';
  const editUser = one(sp.user);
  const isNew = one(sp.new) === '1';
  const q = one(sp.q) || undefined;
  const self0 = `/admin/htx/${id}`;

  const [htx, users, otpOn, viewable, allHtx] = await Promise.all([
    load((o) => adminHtxGet(id, o)),
    load((o) => adminAccountsList({ htxId: id, status, q, page }, o)),
    otpEnabled(),
    load((o) => adminLinkViewable(id, o)),
    load((o) => adminHtxList({ pageSize: 100 }, o)),
  ]);
  const [provinces, communes, editing, overview] = await Promise.all([
    editHtx ? load((o) => adminCatalogListProvinces(o)) : Promise.resolve({ items: [] }),
    editHtx && htx.provinceCode
      ? load((o) => adminCatalogListCommunes(htx.provinceCode ?? '', o))
      : Promise.resolve({ items: [] }),
    editUser ? load((o) => adminAccountsGet(editUser, o)) : Promise.resolve(undefined),
    tab === 'overview' ? load((o) => adminDataHtxOverview(id, o)) : Promise.resolve(undefined),
  ]);
  const base = { tab, status, q, page: page > 1 ? page : undefined };
  const self = href(self0, base);
  const back = queryString(base);
  const fixedHtx = {
    id: htx.id,
    name: htx.name,
    enabledModules: htx.enabledModules as ModuleKey[],
  };

  const done = one(sp.done);
  const n = one(sp.n) ?? '';
  const toast =
    done === 'saved'
      ? { title: n ? a.doneSaved(n) : t.doneSaved(htx.name) }
      : done === 'deactivated'
        ? { title: t.doneDeactivated(htx.name) }
        : done === 'activated'
          ? { title: t.doneActivated(htx.name) }
          : done === 'locked'
            ? { title: a.doneLocked(n) }
            : done === 'unlocked'
              ? { title: a.doneUnlocked(n) }
              : undefined;

  return (
    <>
      <PageTop
        title={htx.name}
        crumb={[vi.admin.navManage, { label: t.title, href: '/admin/htx' }]}
      />
      <Content>
        <HtxHead
          id={htx.id}
          name={htx.name}
          sub={t.headSub(htx.registrationNo, htx.address, htx.representative)}
          stats={[
            {
              title: t.statModules,
              value: t.moduleCount(htx.enabledModules.length, MODULES.length),
            },
            { title: t.statUsers, value: String(users.counts.all) },
            { title: t.statViewable, value: t.viewableValue(viewable.items.length) },
          ]}
          tabs={[
            {
              label: d.tabOverview,
              href: href(self0, { tab: 'overview' }),
              on: tab === 'overview',
            },
            { label: `${t.tabUsers} ${users.counts.all}`, href: self0, on: !tab },
            {
              label: t.tabModules(htx.enabledModules.length, MODULES.length),
              href: href(self0, { tab: 'profile', edit: 'htx' }),
              on: tab === 'profile',
            },
          ]}
          others={allHtx.items.map((h) => ({ id: h.id, name: h.name }))}
        />
        {htx.activeManagerCount === 0 ? (
          <p
            role="alert"
            className="rounded-md bg-danger-soft px-3.5 py-2.5 text-[13px] text-danger-strong"
          >
            {t.managerMissing}
          </p>
        ) : null}
        {overview ? (
          <HtxOverviewTab o={overview} />
        ) : tab ? (
          <ModulesTab htx={htx} editHref={href(self0, { ...base, edit: 'htx' })} />
        ) : (
          <>
            <Toolbar>
              <SearchBox placeholder={t.searchUsers} value={q} keep={{ status }} />
              <TabLink href={href(self0, { q })} on={!status}>
                {vi.admin.all} {users.counts.all}
              </TabLink>
              <TabLink href={href(self0, { q, status: 'active' })} on={status === 'active'}>
                {a.tabActive} {users.counts.active}
              </TabLink>
              <TabLink href={href(self0, { q, status: 'inactive' })} on={status === 'inactive'}>
                {a.tabLocked} {users.counts.inactive}
              </TabLink>
              <Spacer />
              {htx.status === 'active' ? (
                <Link href={href(self0, { ...base, new: 1 })} className="adm-btn">
                  {a.addUser}
                </Link>
              ) : null}
            </Toolbar>
            <Table
              cols={a.userCols}
              template={TEMPLATE}
              footer={
                <Pager
                  page={users.page}
                  pageSize={users.pageSize}
                  total={users.total}
                  link={(p) => href(self0, { ...base, page: p })}
                />
              }
            >
              {users.items.length === 0 ? <EmptyRow text={t.noUsers} /> : null}
              {users.items.map((u) => (
                <Row key={u.id} template={TEMPLATE} highlight={u.id === editUser}>
                  <Cell first>
                    {u.fullName}
                    {u.email ? (
                      <small className="block font-normal text-text-muted">{u.email}</small>
                    ) : null}
                  </Cell>
                  <Cell>{u.phone}</Cell>
                  <Cell>{roleText(u)}</Cell>
                  <Cell>{modulesText(u) || undefined}</Cell>
                  <Cell>{u.viewHtx.map((h) => h.name).join(', ') || undefined}</Cell>
                  <Cell>{statusBadge(u)}</Cell>
                  <ActionCell>
                    <Link href={href(self0, { ...base, user: u.id })} className="adm-link">
                      {vi.admin.edit}
                    </Link>
                  </ActionCell>
                </Row>
              ))}
            </Table>
          </>
        )}
      </Content>
      {toast ? <Toast {...toast} closeHref={self} /> : null}
      {done === 'error' ? <Toast title={n} closeHref={self} error /> : null}
      {editHtx ? (
        <Drawer title={t.editTitle(htx.name)} sub={t.sub} closeHref={self}>
          <WebSuaHTX
            value={htx}
            provinces={provinces.items}
            communes={communes.items}
            cancelHref={self}
          />
        </Drawer>
      ) : null}
      {isNew || editing ? (
        <Drawer title={editing ? a.titleEdit : a.titleNewUser} sub={a.sub} closeHref={self}>
          {editing ? (
            <WebSuaNguoiDung
              key={editing.id}
              value={editing}
              fixedHtx={fixedHtx}
              otpOn={otpOn}
              path={self0}
              back={back}
              cancelHref={self}
            />
          ) : (
            <WebThemNguoiDung
              key="new"
              fixedHtx={fixedHtx}
              otpOn={otpOn}
              path={self0}
              back={back}
              cancelHref={self}
            />
          )}
        </Drawer>
      ) : null}
    </>
  );
}

/** Artboard WebHTXTongQuan: tab Tổng quan của một HTX (module đang bật, kế hoạch, nhật ký, kho, hoạt động). */
function HtxOverviewTab({ o }: { o: Awaited<ReturnType<typeof adminDataHtxOverview>>['data'] }) {
  const season = o.season
    ? vi.catalog.season.name(vi.catalog.seasonKind[o.season.kind], o.season.year)
    : d.noSeason;
  const seasonKind = o.season ? vi.catalog.seasonKind[o.season.kind] : undefined;
  return (
    <>
      <Kpis
        items={[
          {
            title: d.kpiModules,
            value: `${o.modulesOn} / ${o.modulesTotal}`,
            sub: d.kpiModulesSub,
          },
          {
            title: d.kpiPlans(seasonKind),
            value: d.kpiPlansValue(o.plans),
            sub: [
              formatArea(o.planAreaHa),
              o.livestockHeads > 0 ? vi.adminData.heads(String(o.livestockHeads)) : undefined,
              o.varieties.join(', '),
            ]
              .filter(Boolean)
              .join(' · '),
          },
          {
            title: d.kpiDiary,
            value: d.kpiDiaryValue(o.stepsConfirmed, o.stepsDue),
            sub: d.kpiDiarySub(o.onTimePct),
          },
          {
            title: d.kpiStock,
            value: d.kpiStockValue(o.materials),
            sub: d.kpiStockSub(o.lowStock),
          },
        ]}
      />
      <div className="grid min-h-0 flex-1 grid-cols-[1.4fr_1fr] gap-3.5 max-md:grid-cols-1">
        <Panel title={d.progressTitle(season)}>
          <Bars
            rows={o.progress.map((p) => ({
              key: p.planId,
              name: p.label,
              pct: p.total ? Math.floor((p.done * 100) / p.total) : 0,
            }))}
          />
        </Panel>
        <Panel title={d.htxActivities}>
          <Activities items={o.activities} />
        </Panel>
      </div>
    </>
  );
}

/** Tab Module: công tắc từng module (chỉ xem) và trạng thái HTX; sửa trong drawer WebSuaHTX. */
function ModulesTab({
  htx,
  editHref,
}: {
  htx: Awaited<ReturnType<typeof adminHtxGet>>['data'];
  editHref: string;
}) {
  return (
    <section className="flex flex-col gap-3 rounded-lg bg-surface px-[18px] py-4 shadow-sm">
      <div className="flex items-center gap-2.5">
        <h3 className="m-0 flex-1 text-[15px] font-bold">{t.modules}</h3>
        <Badge tone={htx.status === 'active' ? 'ok' : 'neu'}>
          {htx.status === 'active' ? t.active : t.inactive}
        </Badge>
        <Link href={editHref} className="adm-btn">
          {t.titleEdit}
        </Link>
      </div>
      <ul className="m-0 grid list-none grid-cols-2 overflow-hidden rounded-md border-[1.5px] border-border p-0">
        {MODULES.map((m, i) => {
          const on = htx.enabledModules.includes(m);
          return (
            <li
              key={m}
              className={`flex items-center gap-2 px-3 py-[9px] text-[13px] ${i > 1 ? 'border-t border-divider' : ''} ${i % 2 === 0 ? 'border-r border-divider' : ''}`}
            >
              <span className={`flex-1 ${on ? '' : 'text-text-muted'}`}>{vi.module[m]}</span>
              <Badge tone={on ? 'ok' : 'neu'}>{on ? t.on : t.off}</Badge>
            </li>
          );
        })}
      </ul>
      <p className="m-0 text-xs text-text-muted">{t.moduleHint}</p>
    </section>
  );
}
