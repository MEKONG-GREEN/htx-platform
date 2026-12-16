import Link from 'next/link';
import { adminCatalogListSeasons, adminCatalogSeasonDefaults } from '@htx/api-client';
import { type SeasonStatus, formatDate, todayVn, vi } from '@htx/shared';
import {
  ActionCell,
  Badge,
  Cell,
  Content,
  Drawer,
  EmptyRow,
  Row,
  Spacer,
  TabLink,
  Table,
  Toast,
  Toolbar,
  type Tone,
} from '@/components/admin/ui';
import { PageTop } from '@/components/admin/page-top';
import { href, load } from '@/lib/admin';
import { EditSeasonForm, NewYearForm } from './season-forms';

const t = vi.catalog.season;
const LIST = '/admin/catalog/seasons';
const TEMPLATE = 'minmax(0,1.4fr) repeat(3,minmax(0,1fr)) 120px';
const TONE: Record<SeasonStatus, Tone> = { running: 'ok', upcoming: 'info', closed: 'neu' };

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/** FN-01 Mùa vụ: tab theo năm sản xuất, mỗi năm 3 mùa và mùa Cả năm. */
export default async function SeasonsPage({ searchParams }: PageProps<'/admin/catalog/seasons'>) {
  const sp = await searchParams;
  const all = await load((o) => adminCatalogListSeasons(undefined, o));
  const thisYear = Number(todayVn().slice(0, 4));
  const yearParam = Number(one(sp.year));
  const year =
    Number.isInteger(yearParam) && yearParam > 0
      ? yearParam
      : (all.years.find((y) => y <= thisYear) ?? all.years[0] ?? thisYear);
  const items = all.items.filter((s) => s.year === year);
  const list = href(LIST, { year });

  const editId = one(sp.edit);
  const editing = editId ? all.items.find((s) => s.id === editId) : undefined;
  const isNew = one(sp.new) === '1';
  const freeYears = [thisYear - 1, thisYear, thisYear + 1, thisYear + 2].filter(
    (y) => !all.years.includes(y),
  );
  const nyParam = Number(one(sp.ny));
  const newYear = freeYears.includes(nyParam)
    ? nyParam
    : (freeYears.find((y) => y >= thisYear) ?? thisYear + 1);
  const defaults = isNew
    ? await load((o) => adminCatalogSeasonDefaults({ year: newYear }, o))
    : undefined;

  const done = one(sp.done);
  const toast =
    done === 'created'
      ? {
          title: t.doneCreated(t.yearLabel(year)),
          sub: t.doneCreatedSub,
          next: [t.doneCreatedNext],
        }
      : done === 'saved'
        ? { title: t.doneSaved }
        : done === 'closed'
          ? { title: t.doneClosed, sub: t.doneClosedSub }
          : undefined;

  return (
    <>
      <PageTop title={t.title} />
      <Content>
        <Toolbar>
          {all.years.map((y) => (
            <TabLink key={y} href={href(LIST, { year: y })} on={y === year}>
              {t.yearLabel(y)}
            </TabLink>
          ))}
          <Spacer />
          <Link href={href(LIST, { year, new: 1 })} className="adm-btn">
            {t.add}
          </Link>
        </Toolbar>
        <Table cols={t.cols} template={TEMPLATE}>
          {items.length === 0 ? <EmptyRow text={t.emptyYear} /> : null}
          {items.map((s) => (
            <Row key={s.id} template={TEMPLATE} highlight={s.id === editId}>
              <Cell first>{t.name(vi.catalog.seasonKind[s.kind], s.year)}</Cell>
              <Cell>{formatDate(s.startsOn)}</Cell>
              <Cell>{formatDate(s.endsOn)}</Cell>
              <Cell>
                <Badge tone={TONE[s.status]}>{vi.catalog.seasonStatus[s.status]}</Badge>
              </Cell>
              <ActionCell>
                <Link href={href(LIST, { year, edit: s.id })} className="adm-link">
                  {vi.admin.edit}
                </Link>
              </ActionCell>
            </Row>
          ))}
        </Table>
      </Content>
      {toast ? <Toast {...toast} closeHref={list} /> : null}
      {isNew && defaults ? (
        <Drawer title={t.titleNew} sub={t.sub} closeHref={list}>
          <NewYearForm
            year={newYear}
            years={freeYears}
            defaults={defaults.seasons}
            cancelHref={list}
          />
        </Drawer>
      ) : null}
      {editing ? (
        <Drawer
          title={t.title2}
          sub={t.name(vi.catalog.seasonKind[editing.kind], editing.year)}
          closeHref={list}
        >
          <EditSeasonForm
            id={editing.id}
            year={editing.year}
            name={t.name(vi.catalog.seasonKind[editing.kind], editing.year)}
            startsOn={editing.startsOn}
            endsOn={editing.endsOn}
            closed={editing.status === 'closed'}
            cancelHref={list}
          />
        </Drawer>
      ) : null}
    </>
  );
}
