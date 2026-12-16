import Link from 'next/link';
import { notFound } from 'next/navigation';
import {
  type AdminDataRow,
  adminCatalogListSeasons,
  adminDataDiaryGroups,
  adminDataTable,
  adminHtxList,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import {
  ActionCell,
  Badge,
  Cell,
  Content,
  EmptyRow,
  Row,
  Spacer,
  TabLink,
  Table,
  Toolbar,
} from '@/components/admin/ui';
import { PageTop } from '@/components/admin/page-top';
import { href, load } from '@/lib/admin';
import { Filters } from '../../filters';
import { viewCols } from '../../views';

const t = vi.adminData;
const LIST = '/admin/data/diary';
const SELF = '/admin/data/diary/htx';
// Số bước mới nhất hiện dưới mỗi HTX; "Xem tất cả" mở danh sách phẳng của HTX đó.
const PER_GROUP = 5;

function one(v: string | string[] | undefined): string | undefined {
  const s = Array.isArray(v) ? v[0] : v;
  return s === '' ? undefined : s;
}

/**
 * Artboard WebDLNhatKyHTX: Nhật ký "Nhóm theo HTX" (FN-31 B3). Mỗi nhóm: số bản ghi, số kế hoạch, bước đã xác nhận
 * / đến hạn, % đúng lịch, số cần xem lại. Tab "Cần xem lại" chỉ giữ nhóm có bước làm khác quy trình hoặc thiếu ảnh.
 */
export default async function WebDLNhatKyHTX({
  params,
  searchParams,
}: PageProps<'/admin/data/[section]/htx'>) {
  const { section } = await params;
  if (section !== 'diary') notFound();
  const sp = await searchParams;
  const f = {
    htxId: one(sp.htxId),
    seasonId: one(sp.seasonId),
    from: one(sp.from),
    to: one(sp.to),
  };
  const need = one(sp.view) === 'review';
  const [groups, htx, seasons] = await Promise.all([
    load((o) => adminDataDiaryGroups(f, o)),
    load((o) => adminHtxList({ pageSize: 100 }, o)),
    load((o) => adminCatalogListSeasons({}, o)),
  ]);
  const shown = need ? groups.items.filter((g) => g.needReview > 0) : groups.items;
  const seasonId = f.seasonId ?? groups.season?.id;
  // Bước của từng nhóm: tab "Bước đã xác nhận" (hoặc hai tab cần xem lại), mới nhất trước.
  const tables = await Promise.all(
    shown.map(async (g) => {
      const q = { ...f, seasonId, htxId: g.htxId, pageSize: PER_GROUP };
      if (!need) {
        const all = await load((o) => adminDataTable('diary', q, o));
        return { columns: all.columns, rows: all.rows };
      }
      const [dev, photo] = await Promise.all([
        load((o) => adminDataTable('diary', { ...q, tab: 'deviation' }, o)),
        load((o) => adminDataTable('diary', { ...q, tab: 'missing_photo' }, o)),
      ]);
      const seen = new Set<string>();
      const merged = [...dev.rows, ...photo.rows].filter((r) => !seen.has(r.id) && seen.add(r.id));
      return { columns: dev.columns, rows: merged.slice(0, PER_GROUP) };
    }),
  );
  const rows = tables.map((x) => x.rows);
  const cols = viewCols('diary', 'confirmed', tables[0]?.columns ?? []).filter(
    (c) => c.key !== 'htx_name',
  );
  const template = `minmax(0,1fr) minmax(0,1.7fr) repeat(${Math.max(1, cols.length - 2)},minmax(0,1fr)) 120px`;
  const needTotal = groups.items.reduce((n, g) => n + g.needReview, 0);
  const seasonName = (s: { kind: keyof typeof vi.catalog.seasonKind; year: number }) =>
    vi.catalog.season.name(vi.catalog.seasonKind[s.kind], s.year);
  const step = (r: AdminDataRow) => href(LIST, { htxId: r.htxId, seasonId, step: r.id });

  return (
    <>
      <PageTop title={t.groupTitle} crumb={[t.navData, { label: t.section.diary, href: LIST }]} />
      <Content>
        <Filters
          fields={[
            {
              kind: 'select',
              name: 'htxId',
              label: t.filterHtx,
              value: f.htxId,
              options: htx.items.map((h) => ({ value: h.id, label: h.name })),
            },
            {
              kind: 'select',
              name: 'seasonId',
              label: t.filterSeason,
              value: seasonId,
              all: false,
              options: seasons.items.map((s) => ({ value: s.id, label: seasonName(s) })),
            },
            { kind: 'date', name: 'from', label: t.filterFrom, value: f.from },
            { kind: 'date', name: 'to', label: t.filterTo, value: f.to },
          ]}
          keep={{ view: need ? 'review' : undefined }}
          resetHref={SELF}
        />
        <Toolbar>
          <TabLink href={href(SELF, f)} on={!need}>
            {t.groupView}
          </TabLink>
          <TabLink href={href(LIST, f)} on={false}>
            {t.flatView}
          </TabLink>
          <TabLink href={href(SELF, { ...f, view: 'review' })} on={need}>
            {t.needReviewTab} {needTotal}
          </TabLink>
          <Spacer />
          <span className="text-[13px] text-text-muted">{t.groupNote}</span>
        </Toolbar>
        <Table cols={cols.map((c) => c.label)} template={template}>
          {shown.length === 0 ? <EmptyRow text={vi.common.empty} /> : null}
          {shown.map((g, i) => (
            <section key={g.htxId} aria-label={g.htxName}>
              <div className="flex items-center gap-2.5 border-b border-divider bg-surface-alt px-4 py-2">
                <b className="text-sm">{g.htxName}</b>
                <span className="text-[13px] text-text-muted">
                  {t.groupSub(g.records, g.plans, g.onTimePct)} ·{' '}
                  {t.groupConfirmed(g.confirmed, g.due)}
                </span>
                <Spacer />
                <Badge tone={g.needReview > 0 ? 'err' : 'ok'}>
                  {g.needReview > 0 ? t.groupNeed(g.needReview) : t.groupOk}
                </Badge>
                <Link href={href(LIST, { ...f, seasonId, htxId: g.htxId })} className="adm-link">
                  {t.seeAll}
                </Link>
              </div>
              {(rows[i] ?? []).map((r) => (
                <Row key={r.id} template={template}>
                  {cols.map((c, j) => (
                    <Cell key={c.key} first={j === 0}>
                      {c.render(r.cells)}
                    </Cell>
                  ))}
                  <ActionCell>
                    <Link href={step(r)} className="adm-link">
                      {t.viewDetail}
                    </Link>
                  </ActionCell>
                </Row>
              ))}
            </section>
          ))}
        </Table>
      </Content>
    </>
  );
}
