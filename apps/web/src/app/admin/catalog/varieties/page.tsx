import Link from 'next/link';
import { adminCatalogListCrops, adminCatalogListVarieties } from '@htx/api-client';
import { type CropGroup, ENUMS, formatNumber, vi } from '@htx/shared';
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
  Toast,
  Toolbar,
} from '@/components/admin/ui';
import { href, load, queryString } from '@/lib/admin';
import { CropForm, VarietyForm } from './variety-forms';

const t = vi.catalog.variety;
const c = vi.catalog;
const LIST = '/admin/catalog/varieties';
const TEMPLATE = 'minmax(0,1.2fr) repeat(5,minmax(0,1fr)) 120px';

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/** FN-02 Cây trồng, giống: tab theo nhóm cây, tìm theo tên. */
export default async function VarietiesPage({
  searchParams,
}: PageProps<'/admin/catalog/varieties'>) {
  const sp = await searchParams;
  const groupParam = one(sp.cropGroup);
  const cropGroup = (ENUMS.cropGroup as readonly string[]).includes(groupParam ?? '')
    ? (groupParam as CropGroup)
    : undefined;
  const q = one(sp.q);
  const page = Math.max(1, Number(one(sp.page)) || 1);
  const [list, crops] = await Promise.all([
    load((o) => adminCatalogListVarieties({ cropGroup, q, page }, o)),
    load((o) => adminCatalogListCrops(o)),
  ]);
  const base = { cropGroup, q, page: page > 1 ? page : undefined };
  const self = href(LIST, base);
  const editId = one(sp.edit);
  const editing = editId ? list.items.find((v) => v.id === editId) : undefined;

  const done = one(sp.done);
  const n = one(sp.n) ?? '';
  const toast =
    done === 'created'
      ? { title: t.doneCreated(n), next: [t.doneNext] }
      : done === 'saved'
        ? { title: t.doneSaved(n) }
        : done === 'hidden'
          ? { title: t.doneHidden(n) }
          : done === 'shown'
            ? { title: t.doneShown(n) }
            : done === 'crop'
              ? { title: t.cropDone(n) }
              : undefined;

  return (
    <>
      <PageTop title={t.title} />
      <Content>
        <Toolbar>
          <SearchBox placeholder={t.search} value={q} keep={{ cropGroup }} />
          <TabLink href={href(LIST, { q })} on={!cropGroup}>
            {t.all} {list.counts.all}
          </TabLink>
          {ENUMS.cropGroup.map((g) => (
            <TabLink key={g} href={href(LIST, { cropGroup: g, q })} on={cropGroup === g}>
              {c.cropGroup[g]} {list.counts[g]}
            </TabLink>
          ))}
          <Spacer />
          <Link href={href(LIST, { ...base, newCrop: 1 })} className="adm-btn-sec">
            {t.addCrop}
          </Link>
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
              link={(p) => href(LIST, { cropGroup, q, page: p })}
            />
          }
        >
          {list.items.length === 0 ? <EmptyRow text={vi.common.empty} /> : null}
          {list.items.map((v) => (
            <Row key={v.id} template={TEMPLATE} highlight={v.id === editId}>
              <Cell first>{v.name}</Cell>
              <Cell>{v.cropName}</Cell>
              <Cell>{t.days(v.growthDaysMin, v.growthDaysMax)}</Cell>
              <Cell>{v.strawTonPerHa ? t.straw(formatNumber(v.strawTonPerHa)) : undefined}</Cell>
              <Cell>
                {v.seasonKinds.length
                  ? v.seasonKinds.map((k) => c.seasonKind[k]).join(', ')
                  : undefined}
              </Cell>
              <Cell>
                <Badge tone={v.hidden ? 'neu' : 'ok'}>
                  {v.hidden ? vi.admin.hidden : vi.admin.shown}
                </Badge>
              </Cell>
              <ActionCell>
                <Link href={href(LIST, { ...base, edit: v.id })} className="adm-link">
                  {vi.admin.edit}
                </Link>
              </ActionCell>
            </Row>
          ))}
        </Table>
      </Content>
      {toast ? <Toast {...toast} closeHref={self} /> : null}
      {one(sp.new) === '1' || editing ? (
        <Drawer
          title={editing ? t.title2 : t.titleNew}
          sub={editing ? editing.name : t.sub}
          closeHref={self}
        >
          <VarietyForm
            key={editing?.id ?? 'new'}
            value={editing}
            crops={crops.items}
            back={queryString(base)}
            cancelHref={self}
          />
        </Drawer>
      ) : null}
      {one(sp.newCrop) === '1' ? (
        <Drawer title={t.cropTitle} sub={t.cropSub} closeHref={self}>
          <CropForm back="" cancelHref={self} />
        </Drawer>
      ) : null}
    </>
  );
}
