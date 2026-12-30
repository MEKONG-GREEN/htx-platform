import { notFound } from 'next/navigation';
import {
  type AdminDataTableParams,
  adminCatalogListCrops,
  adminCatalogListLivestock,
  adminCatalogListSeasons,
  adminDataDiaryStep,
  adminDataTable,
  adminHtxList,
} from '@htx/api-client';
import { ENUMS, type AdminDataSection, isAdminDataSection, vi } from '@htx/shared';
import {
  ActionCell,
  Badge,
  Cell,
  Content,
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
import { StepDrawer } from '../step-drawer';
import { type FilterField, Filters, type Option } from '../filters';
import { SECTION_MODULE, rowAction, viewCols } from '../views';

const t = vi.adminData;
const SEASONAL: AdminDataSection[] = ['plans', 'diary', 'inventory', 'services', 'staff'];

function one(v: string | string[] | undefined): string | undefined {
  const s = Array.isArray(v) ? v[0] : v;
  return s === '' ? undefined : s;
}

function tabLabel(section: AdminDataSection, key: string, label?: string): string {
  return label ?? (t.tab[section] as Record<string, string>)[key] ?? key;
}

/**
 * Artboard WebDLKeHoach, WebDLNhatKy, WebDLBanHang, WebDLKho, WebDLDichVu, WebDLCongViec, WebDLNongHo (FN-31 B1, B2):
 * dữ liệu một mục của mọi HTX, chỉ xem (không có Thêm/Sửa/Xóa), tab đếm sau lọc, xuất Excel/CSV.
 */
export default async function WebDL({ params, searchParams }: PageProps<'/admin/data/[section]'>) {
  const { section } = await params;
  if (!isAdminDataSection(section)) notFound();
  const sp = await searchParams;
  const f = {
    tab: one(sp.tab),
    htxId: one(sp.htxId),
    seasonId: one(sp.seasonId),
    cropId: one(sp.cropId),
    livestockId: one(sp.livestockId),
    planId: one(sp.planId),
    group: one(sp.group),
    flag: one(sp.flag),
    from: one(sp.from),
    to: one(sp.to),
    q: one(sp.q),
  } satisfies AdminDataTableParams;
  const page = Math.max(1, Number(one(sp.page)) || 1);
  const stepId = section === 'diary' ? one(sp.step) : undefined;
  const reviewing = one(sp.review) === '1';
  const done = one(sp.done);
  const seasonal = SEASONAL.includes(section);
  const bySubject = section === 'plans' || section === 'staff' || section === 'diary';
  const [table, htx, seasons, crops, livestock, plans] = await Promise.all([
    load((o) => adminDataTable(section, { ...f, page }, o)),
    load((o) => adminHtxList({ pageSize: 100 }, o)),
    seasonal ? load((o) => adminCatalogListSeasons({}, o)) : undefined,
    bySubject ? load((o) => adminCatalogListCrops(o)) : undefined,
    bySubject ? load((o) => adminCatalogListLivestock(o)) : undefined,
    section === 'diary'
      ? load((o) =>
          adminDataTable('plans', { htxId: f.htxId, seasonId: f.seasonId, pageSize: 100 }, o),
        )
      : undefined,
  ]);
  const step = stepId ? await load((o) => adminDataDiaryStep(stepId, o)) : undefined;

  const list = `/admin/data/${section}`;
  const filters = { ...f, tab: undefined, q: undefined };
  const base = { ...f, tab: table.tab, page: page > 1 ? page : undefined };
  const self = href(list, base);
  const stepHref = (id: string) => href(list, { ...base, step: id });
  const cols = viewCols(section, table.tab, table.columns);
  const template = `minmax(0,1.1fr) repeat(${Math.max(1, cols.length - 1)},minmax(0,1fr)) 120px`;
  const off = new Set(table.moduleOffHtxIds);
  const moduleName = vi.module[SECTION_MODULE[section]];
  const seasonName = (kind: keyof typeof vi.catalog.seasonKind, year: number) =>
    vi.catalog.season.name(vi.catalog.seasonKind[kind], year);

  const htxOpts: Option[] = htx.items.map((h) => ({ value: h.id, label: h.name }));
  const fields: FilterField[] = [
    { kind: 'select', name: 'htxId', label: t.filterHtx, value: f.htxId, options: htxOpts },
  ];
  if (seasons)
    fields.push({
      kind: 'select',
      name: 'seasonId',
      label: t.filterSeason,
      value: f.seasonId ?? table.season?.id,
      all: false,
      options: seasons.items.map((s) => ({ value: s.id, label: seasonName(s.kind, s.year) })),
    });
  if (crops)
    fields.push({
      kind: 'select',
      name: 'cropId',
      label: t.filterCrop,
      value: f.cropId,
      options: crops.items.map((c) => ({ value: c.id, label: c.name })),
    });
  if (livestock)
    fields.push({
      kind: 'select',
      name: 'livestockId',
      label: t.filterLivestock,
      value: f.livestockId,
      options: livestock.items.map((c) => ({ value: c.id, label: c.name })),
    });
  if (plans)
    fields.push({
      kind: 'select',
      name: 'planId',
      label: t.filterPlan,
      value: f.planId,
      options: plans.rows.map((r) => ({
        value: r.id,
        label: `${r.cells.htx_name} · ${[r.cells.crop, r.cells.variety].filter(Boolean).join(' ')}`,
      })),
    });
  if (section === 'inventory') {
    fields.push({
      kind: 'select',
      name: 'group',
      label: t.filterGroup,
      value: f.group,
      options: ENUMS.materialGroup.map((g) => ({ value: g, label: t.value.group?.[g] ?? g })),
    });
    fields.push({
      kind: 'select',
      name: 'flag',
      label: t.filterAlert,
      value: f.flag,
      options: (['low', 'ok', 'out'] as const).map((v) => ({
        value: v,
        label: t.value.alert?.[v] ?? v,
      })),
    });
  }
  if (section === 'contracts')
    fields.push({
      kind: 'select',
      name: 'flag',
      label: t.filterSign,
      value: f.flag,
      options: (['signed', 'pending'] as const).map((v) => ({
        value: v,
        label: t.value.status?.[v] ?? v,
      })),
    });
  if (section === 'staff')
    fields.push({
      kind: 'check',
      name: 'flag',
      label: t.debtOnly,
      value: 'debt',
      on: f.flag === 'debt',
    });
  if (section === 'diary' || section === 'contracts' || section === 'services') {
    fields.push({ kind: 'date', name: 'from', label: t.filterFrom, value: f.from });
    fields.push({ kind: 'date', name: 'to', label: t.filterTo, value: f.to });
  }

  const xlsx = href(`${list}/export`, { ...f, tab: table.tab, format: 'xlsx' });
  const csv = href(`${list}/export`, {
    tab: table.tab,
    seasonId: f.seasonId ?? table.season?.id,
    format: 'csv',
  });

  return (
    <>
      <PageTop title={t.titleAll(t.section[section])} crumb={t.navData} />
      <Content>
        <Toolbar>
          <SearchBox
            placeholder={t.search[section]}
            value={f.q}
            keep={{ ...filters, tab: table.tab }}
          />
          <Spacer />
          <a href={xlsx} className="adm-btn-sec">
            {t.exportXlsx}
          </a>
          <a href={csv} className="adm-btn-sec" title={t.exportCsvHint}>
            {t.exportCsv}
          </a>
        </Toolbar>
        <Filters fields={fields} keep={{ tab: table.tab, q: f.q }} resetHref={list} />
        <Toolbar>
          {section === 'diary' ? (
            <TabLink href={href(`${list}/htx`, filters)} on={false}>
              {t.groupView}
            </TabLink>
          ) : null}
          {table.tabs.map((x) => (
            <TabLink key={x.key} href={href(list, { ...f, tab: x.key })} on={x.key === table.tab}>
              {tabLabel(section, x.key, x.label)} {x.count}
            </TabLink>
          ))}
          <Spacer />
          <span className="text-[13px] text-text-muted">
            {t.note(table.htxEnabled, table.htxTotal)}
          </span>
        </Toolbar>
        <Table
          cols={cols.map((c) => c.label)}
          template={template}
          footer={
            <Pager
              page={table.page}
              pageSize={table.pageSize}
              total={table.total}
              link={(p) => href(list, { ...base, page: p })}
            />
          }
        >
          {table.rows.length === 0 ? <EmptyRow text={vi.common.empty} /> : null}
          {table.rows.map((r) => (
            <Row key={r.id} template={template} highlight={r.id === stepId}>
              {cols.map((c, i) => (
                <Cell key={c.key} first={i === 0}>
                  {c.render(r.cells)}
                  {i === 0 && off.has(r.htxId) ? (
                    <span className="mt-1 block">
                      <Badge tone="neu" wrap>
                        {t.moduleOff(moduleName)}
                      </Badge>
                    </span>
                  ) : null}
                </Cell>
              ))}
              <ActionCell>{rowAction(section, table.tab, r, stepHref) ?? <span />}</ActionCell>
            </Row>
          ))}
        </Table>
      </Content>
      {done === 'review' ? (
        <Toast title={t.reviewDone} sub={t.reviewDoneSub} closeHref={self} />
      ) : null}
      {step ? (
        <StepDrawer
          step={step}
          closeHref={self}
          stepHref={stepHref(step.id)}
          reviewHref={href(list, { ...base, step: step.id, review: 1 })}
          review={reviewing}
          path={list}
          back={queryString({ ...base, step: step.id })}
        />
      ) : null}
    </>
  );
}
