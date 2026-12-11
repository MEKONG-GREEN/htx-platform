import Link from 'next/link';
import { adminCatalogListVarieties, type Crop, type CropGroupItem } from '@htx/api-client';
import { formatNumber, vi } from '@htx/shared';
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
import { EmptyState, HiddenBadge, LIST, type Search, btnFocus, one, pageOf } from './parts';
import { VarietyForm } from './variety-forms';

const t = vi.catalog.variety;
const c = vi.catalog;
const TEMPLATE = 'minmax(0,1.2fr) minmax(0,1fr) minmax(0,.9fr) repeat(4,minmax(0,1fr)) 80px';

/** Bảng trống: chưa có giống nào, cây chưa có giống (kèm nút thêm), hoặc không giống nào khớp bộ lọc. */
function Empty({ filtered, crop, addHref }: { filtered: boolean; crop?: Crop; addHref: string }) {
  if (filtered) {
    return (
      <EmptyState icon="sprout" title={t.emptyFiltered} hint={t.emptyFilteredHint}>
        <Link href={href(LIST, { tab: 'varieties' })} className={`adm-btn-sec ${btnFocus}`}>
          {t.clearFilter}
        </Link>
      </EmptyState>
    );
  }
  return (
    <EmptyState icon="sprout" title={crop ? t.emptyCrop(crop.name) : t.emptyAll} hint={t.emptyHint}>
      <Link href={addHref} className={`adm-btn ${btnFocus}`}>
        {t.add}
      </Link>
    </EmptyState>
  );
}

/**
 * Tab Giống (mặc định): tìm theo tên giống hoặc cây, lọc Nhóm cây (cropGroup) rồi Cây trồng trong nhóm (cropId),
 * phân trang. Giống mới chọn sẵn cây đang lọc.
 */
export async function VarietiesTab({
  sp,
  groups,
  crops,
}: {
  sp: Search;
  groups: readonly CropGroupItem[];
  crops: readonly Crop[];
}) {
  const groupParam = one(sp.cropGroup);
  const cropGroup = groups.some((g) => g.code === groupParam) ? groupParam : undefined;
  const cropChoices = cropGroup ? crops.filter((cr) => cr.cropGroup === cropGroup) : crops;
  const crop = cropChoices.find((cr) => cr.id === one(sp.cropId));
  const q = one(sp.q) || undefined;
  const page = pageOf(sp);
  const list = await load((o) =>
    adminCatalogListVarieties({ cropGroup, cropId: crop?.id, q, page }, o),
  );
  const base = {
    tab: 'varieties',
    cropGroup,
    cropId: crop?.id,
    q,
    page: page > 1 ? page : undefined,
  };
  const self = href(LIST, base);
  const editId = one(sp.edit);
  const editing = editId ? list.items.find((v) => v.id === editId) : undefined;
  const groupName = new Map(groups.map((g) => [g.code, g.name]));
  // Giống mới chỉ chọn cây đang hiện; giống đang sửa giữ được cây hiện tại dù cây đã ẩn.
  const cropOptions = crops.filter((cr) => !cr.hidden || cr.id === editing?.cropId);
  const addHref = href(LIST, { ...base, new: 1 });
  return (
    <>
      <Toolbar>
        <FilterBar
          key={`${cropGroup}|${crop?.id}|${q}`}
          search={{ placeholder: t.search, value: q }}
          keep={{ tab: 'varieties' }}
          selects={[
            {
              name: 'cropGroup',
              label: t.filterGroup,
              value: cropGroup,
              options: groups.map((g) => ({ value: g.code, label: g.name })),
              resets: ['cropId'],
            },
            {
              name: 'cropId',
              label: t.filterCrop,
              value: crop?.id,
              // Đủ cây trồng kèm nhóm: ô Cây trồng tự thu theo Nhóm cây đang chọn ngay trên trình duyệt.
              options: crops.map((cr) => ({
                value: cr.id,
                label: cr.name,
                parentValue: cr.cropGroup,
              })),
              parent: 'cropGroup',
            },
          ]}
        />
        <Spacer />
        <Link href={addHref} className={`adm-btn ${btnFocus}`}>
          {t.add}
        </Link>
      </Toolbar>
      {list.total === 0 ? (
        <Empty filtered={!!q || (!!cropGroup && !crop)} crop={crop} addHref={addHref} />
      ) : (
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
          {list.items.map((v) => (
            <Row key={v.id} template={TEMPLATE} highlight={v.id === editId}>
              <Cell first>{v.name}</Cell>
              <Cell>{v.cropName}</Cell>
              <Cell>{groupName.get(v.cropGroup)}</Cell>
              <Cell>{t.days(v.growthDaysMin, v.growthDaysMax)}</Cell>
              <Cell>{v.strawTonPerHa ? t.straw(formatNumber(v.strawTonPerHa)) : undefined}</Cell>
              <Cell>
                {v.seasonKinds.length
                  ? v.seasonKinds.map((k) => c.seasonKind[k]).join(', ')
                  : undefined}
              </Cell>
              <Cell>
                <HiddenBadge hidden={v.hidden} />
              </Cell>
              <ActionCell>
                <Link href={href(LIST, { ...base, edit: v.id })} className={`adm-link ${btnFocus}`}>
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
          <VarietyForm
            key={editing?.id ?? 'new'}
            value={editing}
            crops={cropOptions}
            defaultCropId={crop && !crop.hidden ? crop.id : undefined}
            back={queryString(base)}
            cancelHref={self}
          />
        </Drawer>
      ) : null}
    </>
  );
}
