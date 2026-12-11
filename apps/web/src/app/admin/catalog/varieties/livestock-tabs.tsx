import Link from 'next/link';
import { adminCatalogListLivestockBreeds, type Livestock } from '@htx/api-client';
import { vi } from '@htx/shared';
import {
  ActionCell,
  Cell,
  Drawer,
  Pager,
  Row,
  Spacer,
  Table,
  Toolbar,
} from '@/components/admin/ui';
import { href, load, queryString } from '@/lib/admin';
import { FilterBar } from './filter-bar';
import { BreedForm, LivestockForm } from './livestock-forms';
import {
  CountLink,
  EmptyState,
  HiddenBadge,
  LIST,
  type Search,
  btnFocus,
  one,
  pageOf,
} from './parts';

const t = vi.catalog.livestock;
const v = vi.catalog.variety;
const SECTION = 'livestock';
const ANIMAL_TEMPLATE = 'minmax(0,1.4fr) repeat(2,minmax(0,1fr)) 80px';
const BREED_TEMPLATE = 'minmax(0,1.2fr) repeat(4,minmax(0,1fr)) 80px';

/** Tab Vật nuôi: tên, số giống (bấm mở tab Giống lọc theo vật nuôi), trạng thái; bấm Sửa để đổi tên, ẩn hoặc xóa. */
export function AnimalsTab({ sp, livestock }: { sp: Search; livestock: readonly Livestock[] }) {
  const base = { section: SECTION, tab: 'animals' };
  const self = href(LIST, base);
  const editId = one(sp.edit);
  const editing = editId ? livestock.find((l) => l.id === editId) : undefined;
  const addHref = href(LIST, { ...base, new: 1 });
  return (
    <>
      <Toolbar>
        <Spacer />
        <Link href={addHref} className={`adm-btn ${btnFocus}`}>
          {t.add}
        </Link>
      </Toolbar>
      {livestock.length === 0 ? (
        <EmptyState icon="paw" title={t.noAnimals} hint={t.introAnimals}>
          <Link href={addHref} className={`adm-btn ${btnFocus}`}>
            {t.add}
          </Link>
        </EmptyState>
      ) : (
        <Table cols={t.cols} template={ANIMAL_TEMPLATE}>
          {livestock.map((l) => (
            <Row key={l.id} template={ANIMAL_TEMPLATE} highlight={l.id === editId}>
              <Cell first>{l.name}</Cell>
              <Cell>
                <CountLink
                  href={href(LIST, { section: SECTION, tab: 'breeds', livestockId: l.id })}
                  n={l.breedCount}
                  label={t.viewBreeds(l.breedCount, l.name)}
                />
              </Cell>
              <Cell>
                <HiddenBadge hidden={l.hidden} />
              </Cell>
              <ActionCell>
                <Link href={href(LIST, { ...base, edit: l.id })} className={`adm-link ${btnFocus}`}>
                  {vi.admin.edit}
                </Link>
              </ActionCell>
            </Row>
          ))}
        </Table>
      )}
      {one(sp.new) === '1' || editing ? (
        <Drawer
          title={editing ? t.title2 : t.titleNew}
          sub={editing ? editing.name : t.sub}
          closeHref={self}
        >
          <LivestockForm
            key={editing?.id ?? 'new'}
            value={editing}
            back={queryString(base)}
            cancelHref={self}
          />
        </Drawer>
      ) : null}
    </>
  );
}

/** Tab Giống (mặc định): tìm theo tên giống hoặc vật nuôi, lọc Vật nuôi (livestockId), phân trang. */
export async function BreedsTab({
  sp,
  livestock,
}: {
  sp: Search;
  livestock: readonly Livestock[];
}) {
  const animal = livestock.find((l) => l.id === one(sp.livestockId));
  const q = one(sp.q) || undefined;
  const page = pageOf(sp);
  const list = await load((o) =>
    adminCatalogListLivestockBreeds({ livestockId: animal?.id, q, page }, o),
  );
  const base = {
    section: SECTION,
    tab: 'breeds',
    livestockId: animal?.id,
    q,
    page: page > 1 ? page : undefined,
  };
  const self = href(LIST, base);
  const editId = one(sp.edit);
  const editing = editId ? list.items.find((b) => b.id === editId) : undefined;
  // Giống mới chỉ chọn vật nuôi đang hiện; giống đang sửa giữ được vật nuôi hiện tại dù đã ẩn.
  const options = livestock.filter((l) => !l.hidden || l.id === editing?.livestockId);
  const addHref = href(LIST, { ...base, new: 1 });
  return (
    <>
      <Toolbar>
        <FilterBar
          key={`${animal?.id}|${q}`}
          search={{ placeholder: t.search, value: q }}
          keep={{ section: SECTION, tab: 'breeds' }}
          selects={[
            {
              name: 'livestockId',
              label: t.filterAnimal,
              value: animal?.id,
              options: livestock.map((l) => ({ value: l.id, label: l.name })),
            },
          ]}
        />
        <Spacer />
        <Link href={addHref} className={`adm-btn ${btnFocus}`}>
          {t.addBreed}
        </Link>
      </Toolbar>
      {list.total === 0 ? (
        q ? (
          <EmptyState icon="paw" title={v.emptyFiltered} hint={v.emptyFilteredHint}>
            <Link
              href={href(LIST, { section: SECTION, tab: 'breeds' })}
              className={`adm-btn-sec ${btnFocus}`}
            >
              {v.clearFilter}
            </Link>
          </EmptyState>
        ) : (
          <EmptyState
            icon="paw"
            title={animal ? t.emptyAnimal(animal.name) : v.emptyAll}
            hint={t.emptyHint}
          >
            <Link href={addHref} className={`adm-btn ${btnFocus}`}>
              {t.addBreed}
            </Link>
          </EmptyState>
        )
      ) : (
        <Table
          cols={t.breedCols}
          template={BREED_TEMPLATE}
          footer={
            <Pager
              page={list.page}
              pageSize={list.pageSize}
              total={list.total}
              link={(p) => href(LIST, { ...base, page: p })}
            />
          }
        >
          {list.items.map((b) => (
            <Row key={b.id} template={BREED_TEMPLATE} highlight={b.id === editId}>
              <Cell first>{b.name}</Cell>
              <Cell>{b.livestockName}</Cell>
              <Cell>{v.days(b.raisingDaysMin, b.raisingDaysMax)}</Cell>
              <Cell>{vi.catalog.yieldUnit[b.yieldUnit]}</Cell>
              <Cell>
                <HiddenBadge hidden={b.hidden} />
              </Cell>
              <ActionCell>
                <Link href={href(LIST, { ...base, edit: b.id })} className={`adm-link ${btnFocus}`}>
                  {vi.admin.edit}
                </Link>
              </ActionCell>
            </Row>
          ))}
        </Table>
      )}
      {one(sp.new) === '1' || editing ? (
        <Drawer
          title={editing ? t.breedTitle : t.breedTitleNew}
          sub={editing ? editing.name : t.breedSub}
          closeHref={self}
        >
          <BreedForm
            key={editing?.id ?? 'new'}
            value={editing}
            livestock={options}
            defaultLivestockId={animal && !animal.hidden ? animal.id : undefined}
            back={queryString(base)}
            cancelHref={self}
          />
        </Drawer>
      ) : null}
    </>
  );
}
