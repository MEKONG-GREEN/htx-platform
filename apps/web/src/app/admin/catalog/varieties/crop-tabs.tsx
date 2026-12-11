import Link from 'next/link';
import type { Crop, CropGroupItem } from '@htx/api-client';
import { formatNumber, vi } from '@htx/shared';
import {
  ActionCell,
  Badge,
  Cell,
  Drawer,
  Row,
  Spacer,
  Table,
  Toolbar,
} from '@/components/admin/ui';
import { href, queryString } from '@/lib/admin';
import { CropForm, CropGroupForm } from './crop-forms';
import { FilterBar } from './filter-bar';
import { CountLink, EmptyState, HiddenBadge, LIST, type Search, btnFocus, one } from './parts';

const t = vi.catalog.variety;
const CROP_TEMPLATE = 'minmax(0,1.4fr) repeat(3,minmax(0,1fr)) 80px';
const GROUP_TEMPLATE = 'minmax(0,1.4fr) repeat(3,minmax(0,1fr)) 80px';

/** Tab Nhóm cây: tên, số cây trồng (bấm mở tab Cây trồng lọc theo nhóm), số loại máy, nhóm gốc hay Admin thêm. */
export function GroupsTab({ sp, groups }: { sp: Search; groups: readonly CropGroupItem[] }) {
  const base = { tab: 'groups' };
  const self = href(LIST, base);
  const editCode = one(sp.edit);
  const editing = editCode ? groups.find((g) => g.code === editCode) : undefined;
  return (
    <>
      <Toolbar>
        <Spacer />
        <Link href={href(LIST, { ...base, new: 1 })} className={`adm-btn ${btnFocus}`}>
          {t.addGroup}
        </Link>
      </Toolbar>
      <Table cols={t.groupCols} template={GROUP_TEMPLATE}>
        {groups.map((g) => (
          <Row key={g.code} template={GROUP_TEMPLATE} highlight={g.code === editCode}>
            <Cell first>{g.name}</Cell>
            <Cell>
              <CountLink
                href={href(LIST, { tab: 'crops', group: g.code })}
                n={g.cropCount}
                label={t.viewCrops(g.cropCount, g.name)}
              />
            </Cell>
            <Cell>{formatNumber(g.machineTypeCount)}</Cell>
            <Cell>
              <Badge tone={g.builtin ? 'info' : 'neu'}>{g.builtin ? t.builtin : t.custom}</Badge>
            </Cell>
            <ActionCell>
              <Link href={href(LIST, { ...base, edit: g.code })} className={`adm-link ${btnFocus}`}>
                {vi.admin.edit}
              </Link>
            </ActionCell>
          </Row>
        ))}
      </Table>
      {one(sp.new) === '1' || editing ? (
        <Drawer
          title={editing ? t.groupEdit : t.groupTitle}
          sub={editing ? editing.name : t.groupSub}
          closeHref={self}
        >
          <CropGroupForm
            key={editing?.code ?? 'new'}
            value={editing}
            back={queryString(base)}
            cancelHref={self}
          />
        </Drawer>
      ) : null}
    </>
  );
}

/** Tab Cây trồng: lọc Nhóm cây (group); tên, nhóm, số giống (bấm mở tab Giống lọc theo cây), trạng thái. */
export function CropsTab({
  sp,
  groups,
  crops,
}: {
  sp: Search;
  groups: readonly CropGroupItem[];
  crops: readonly Crop[];
}) {
  const groupParam = one(sp.group);
  const group = groups.some((g) => g.code === groupParam) ? groupParam : undefined;
  const base = { tab: 'crops', group };
  const self = href(LIST, base);
  const shown = group ? crops.filter((cr) => cr.cropGroup === group) : crops;
  const editId = one(sp.edit);
  const editing = editId ? crops.find((cr) => cr.id === editId) : undefined;
  const addHref = href(LIST, { ...base, new: 1 });
  return (
    <>
      <Toolbar>
        <FilterBar
          key={group ?? ''}
          keep={{ tab: 'crops' }}
          selects={[
            {
              name: 'group',
              label: t.filterGroup,
              value: group,
              options: groups.map((g) => ({ value: g.code, label: g.name })),
            },
          ]}
        />
        <Spacer />
        <Link href={addHref} className={`adm-btn ${btnFocus}`}>
          {t.addCrop}
        </Link>
      </Toolbar>
      {shown.length === 0 ? (
        <EmptyState icon="sprout" title={t.noCrops} hint={t.introCrops}>
          <Link href={addHref} className={`adm-btn ${btnFocus}`}>
            {t.addCrop}
          </Link>
        </EmptyState>
      ) : (
        <Table cols={t.cropCols} template={CROP_TEMPLATE}>
          {shown.map((cr) => (
            <Row key={cr.id} template={CROP_TEMPLATE} highlight={cr.id === editId}>
              <Cell first>{cr.name}</Cell>
              <Cell>{cr.cropGroupName}</Cell>
              <Cell>
                <CountLink
                  href={href(LIST, { tab: 'varieties', cropGroup: cr.cropGroup, cropId: cr.id })}
                  n={cr.varietyCount}
                  label={t.viewVarieties(cr.varietyCount, cr.name)}
                />
              </Cell>
              <Cell>
                <HiddenBadge hidden={cr.hidden} />
              </Cell>
              <ActionCell>
                <Link
                  href={href(LIST, { ...base, edit: cr.id })}
                  className={`adm-link ${btnFocus}`}
                >
                  {vi.admin.edit}
                </Link>
              </ActionCell>
            </Row>
          ))}
        </Table>
      )}
      {one(sp.new) === '1' || editing ? (
        <Drawer
          title={editing ? t.cropEdit : t.cropTitle}
          sub={editing ? editing.name : t.cropSub}
          closeHref={self}
        >
          <CropForm
            key={editing?.id ?? 'new'}
            value={editing}
            groups={groups}
            defaultGroup={group}
            back={queryString(base)}
            cancelHref={self}
          />
        </Drawer>
      ) : null}
    </>
  );
}
