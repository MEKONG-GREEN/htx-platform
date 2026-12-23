import Link from 'next/link';
import { type AccountRole, adminAccountsGet, adminAccountsList } from '@htx/api-client';
import { vi } from '@htx/shared';
import {
  ActionCell,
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
import { AutoForm } from '@/components/admin/auto-form';
import { href, load, queryString } from '@/lib/admin';
import { WebSuaTaiKhoan, WebThemTaiKhoan } from './account-form';
import { activationBadge, lastLogin, roleText, statusBadge } from './account-row';
import { activeHtxOptions, otpEnabled, withAccountHtx } from './data';

const t = vi.account;
const LIST = '/admin/accounts';
const TEMPLATE =
  'minmax(0,1.3fr) minmax(0,.9fr) minmax(0,1.1fr) minmax(0,1.2fr) minmax(0,1fr) minmax(0,1fr) minmax(0,.9fr) 70px';
const ROLES: AccountRole[] = ['admin', 'manager', 'staff'];

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/** FN-08: mọi tài khoản, lọc theo HTX, vai trò, trạng thái; thêm, sửa, khóa, đặt lại mật khẩu. */
/** Artboard WebTaiKhoan: mọi tài khoản trong hệ thống (FN-08 B1). */
export default async function WebTaiKhoan({ searchParams }: PageProps<'/admin/accounts'>) {
  const sp = await searchParams;
  const statusParam = one(sp.status);
  const status = statusParam === 'active' || statusParam === 'inactive' ? statusParam : undefined;
  const roleParam = one(sp.role) as AccountRole | undefined;
  const role = roleParam && ROLES.includes(roleParam) ? roleParam : undefined;
  const htxId = one(sp.htx);
  const q = one(sp.q);
  const page = Math.max(1, Number(one(sp.page)) || 1);
  const editId = one(sp.edit);
  const isNew = one(sp.new) === '1';
  const [list, htxOptions, otpOn] = await Promise.all([
    load((o) => adminAccountsList({ status, role, htxId, q, page }, o)),
    activeHtxOptions(),
    otpEnabled(),
  ]);
  const base = { status, role, htx: htxId, q, page: page > 1 ? page : undefined };
  const self = href(LIST, base);
  const back = queryString(base);
  const editing = editId
    ? (list.items.find((a) => a.id === editId) ?? (await load((o) => adminAccountsGet(editId, o))))
    : undefined;
  // Form sửa cần module HTX của tài khoản đang bật để hiện bảng quyền đã lưu.
  const editHtxOptions = editing ? await withAccountHtx(htxOptions, editing.htxId) : htxOptions;

  const done = one(sp.done);
  const n = one(sp.n) ?? '';
  const toast =
    done === 'saved'
      ? t.doneSaved(n)
      : done === 'locked'
        ? t.doneLocked(n)
        : done === 'unlocked'
          ? t.doneUnlocked(n)
          : undefined;
  return (
    <>
      <PageTop title={t.title} crumb={vi.admin.navManage} />
      <Content>
        <Toolbar>
          <SearchBox placeholder={t.search} value={q} keep={{ status, role, htx: htxId }} />
          <AutoForm className="flex gap-2.5" label={vi.adminData.filterApply}>
            {q ? <input type="hidden" name="q" value={q} /> : null}
            {status ? <input type="hidden" name="status" value={status} /> : null}
            <select
              name="htx"
              defaultValue={htxId ?? ''}
              className="adm-inp h-10 w-48"
              aria-label={t.htx}
            >
              <option value="">{t.allHtx}</option>
              {htxOptions.map((h) => (
                <option key={h.id} value={h.id}>
                  {h.name}
                </option>
              ))}
            </select>
            <select
              name="role"
              defaultValue={role ?? ''}
              className="adm-inp h-10 w-40"
              aria-label={t.roleLabel}
            >
              <option value="">{t.allRoles}</option>
              {ROLES.map((r) => (
                <option key={r} value={r}>
                  {t.role[r]}
                </option>
              ))}
            </select>
            <Link
              href={href(LIST, { status })}
              className="adm-link flex h-10 items-center text-[13px]"
            >
              {vi.adminData.filterReset}
            </Link>
          </AutoForm>
          <Spacer />
          <Link href="/admin/accounts/bulk" className="adm-btn-sec">
            {vi.bulk.open}
          </Link>
          <Link href={href(LIST, { ...base, new: 1 })} className="adm-btn">
            {t.add}
          </Link>
        </Toolbar>
        <Toolbar>
          <TabLink href={href(LIST, { ...base, status: undefined, page: undefined })} on={!status}>
            {vi.admin.all} {list.counts.all}
          </TabLink>
          <TabLink
            href={href(LIST, { ...base, status: 'active', page: undefined })}
            on={status === 'active'}
          >
            {t.tabActive} {list.counts.active}
          </TabLink>
          <TabLink
            href={href(LIST, { ...base, status: 'inactive', page: undefined })}
            on={status === 'inactive'}
          >
            {t.tabLocked} {list.counts.inactive}
          </TabLink>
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
          {list.items.map((a) => (
            <Row key={a.id} template={TEMPLATE} highlight={a.id === editId}>
              <Cell first>{a.fullName}</Cell>
              <Cell>{a.phone}</Cell>
              <Cell>{roleText(a)}</Cell>
              <Cell>{a.htxName ?? undefined}</Cell>
              <Cell>{lastLogin(a)}</Cell>
              <Cell>{activationBadge(a)}</Cell>
              <Cell>{statusBadge(a)}</Cell>
              <ActionCell>
                <Link href={href(LIST, { ...base, edit: a.id })} className="adm-link">
                  {vi.admin.edit}
                </Link>
              </ActionCell>
            </Row>
          ))}
        </Table>
      </Content>
      {toast ? <Toast title={toast} closeHref={self} /> : null}
      {done === 'error' ? <Toast title={n} closeHref={self} error /> : null}
      {isNew || editing ? (
        <Drawer title={editing ? t.titleEdit : t.titleNew} sub={t.sub} closeHref={self}>
          {editing ? (
            <WebSuaTaiKhoan
              key={editing.id}
              value={editing}
              htxOptions={editHtxOptions}
              otpOn={otpOn}
              path={LIST}
              back={back}
              cancelHref={self}
            />
          ) : (
            <WebThemTaiKhoan
              key="new"
              htxOptions={htxOptions}
              otpOn={otpOn}
              path={LIST}
              back={back}
              cancelHref={self}
            />
          )}
        </Drawer>
      ) : null}
    </>
  );
}
