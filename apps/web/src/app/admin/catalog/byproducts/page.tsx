import Link from 'next/link';
import {
  adminCatalogListByproductParams,
  adminCatalogListByproductPrices,
  adminCatalogListByproducts,
  adminCatalogListProvinces,
} from '@htx/api-client';
import { formatDate, formatNumber, formatVndPer, groupMoneyInput, todayVn, vi } from '@htx/shared';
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
} from '@/components/admin/ui';
import { PageTop } from '@/components/admin/page-top';
import { AutoForm } from '@/components/admin/auto-form';
import { href, load, queryString } from '@/lib/admin';
import { ByproductForm, ParamsForm, PriceForm } from './byproduct-forms';

const t = vi.catalog.byproduct;
const LIST = '/admin/catalog/byproducts';
const TEMPLATE = 'minmax(0,1.4fr) repeat(4,minmax(0,1fr)) 200px';
const PRICE_TEMPLATE = 'minmax(0,1.2fr) repeat(5,minmax(0,1fr)) 16px';

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/** FN-04 Phụ phẩm, quy đổi: loại phụ phẩm, thông số kiểm mẫu có lịch sử, bảng giá theo tỉnh. */
export default async function ByproductsPage({
  searchParams,
}: PageProps<'/admin/catalog/byproducts'>) {
  const sp = await searchParams;
  const view = one(sp.view) === 'prices' ? 'prices' : undefined;
  const show = one(sp.show);
  const filterId = one(sp.byproductId);
  const filterProvince = one(sp.provinceCode);
  const all = await load((o) => adminCatalogListByproducts(o));
  const base = { view, show, byproductId: filterId, provinceCode: filterProvince };
  const self = href(LIST, base);
  const back = queryString(base);

  const editId = one(sp.edit);
  const editing = editId ? all.items.find((b) => b.id === editId) : undefined;
  const paramsId = one(sp.params);
  const paramsOf = paramsId ? all.items.find((b) => b.id === paramsId) : undefined;
  const isNew = one(sp.new) === '1';
  const newPrice = one(sp.newPrice) === '1';

  const [history, prices, provinces] = await Promise.all([
    paramsOf ? load((o) => adminCatalogListByproductParams(paramsOf.id, o)) : undefined,
    view
      ? load((o) =>
          adminCatalogListByproductPrices(
            { byproductId: filterId, provinceCode: filterProvince },
            o,
          ),
        )
      : undefined,
    view ? load((o) => adminCatalogListProvinces(o)) : undefined,
  ]);

  const items = all.items.filter((b) =>
    show === 'visible' ? !b.hidden : show === 'hidden' ? b.hidden : true,
  );
  const visible = all.items.filter((b) => !b.hidden).length;
  const today = todayVn();

  const done = one(sp.done);
  const n = one(sp.n) ?? '';
  const toast =
    done === 'saved'
      ? { title: t.done(n) }
      : done === 'params'
        ? {
            title: t.paramsDone(n),
            sub: t.effectiveFrom(formatDate(new Date())),
            next: [t.paramsDoneNext],
          }
        : done === 'price'
          ? { title: t.priceDone }
          : undefined;

  return (
    <>
      <PageTop title={t.title} />
      <Content>
        <Toolbar>
          <TabLink href={LIST} on={!view && !show}>
            {t.all} {all.items.length}
          </TabLink>
          <TabLink href={href(LIST, { show: 'visible' })} on={!view && show === 'visible'}>
            {t.visible} {visible}
          </TabLink>
          <TabLink href={href(LIST, { show: 'hidden' })} on={!view && show === 'hidden'}>
            {t.hiddenTab} {all.items.length - visible}
          </TabLink>
          <TabLink href={href(LIST, { view: 'prices' })} on={!!view}>
            {t.prices}
          </TabLink>
          <Spacer />
          <Link
            href={href(LIST, view ? { ...base, newPrice: 1 } : { ...base, new: 1 })}
            className="adm-btn"
          >
            {view ? t.addPrice : t.add}
          </Link>
        </Toolbar>
        {view && prices && provinces ? (
          <>
            <AutoForm className="flex items-center gap-2.5" label={t.filter}>
              <input type="hidden" name="view" value="prices" />
              <select
                name="byproductId"
                defaultValue={filterId ?? ''}
                className="adm-inp w-56"
                aria-label={t.name}
              >
                <option value="">{t.allByproducts}</option>
                {all.items.map((b) => (
                  <option key={b.id} value={b.id}>
                    {b.name}
                  </option>
                ))}
              </select>
              <select
                name="provinceCode"
                defaultValue={filterProvince ?? ''}
                className="adm-inp w-56"
                aria-label={t.province}
              >
                <option value="">{t.allProvinces}</option>
                {provinces.items.map((p) => (
                  <option key={p.code} value={p.code}>
                    {p.name}
                  </option>
                ))}
              </select>
              <Link
                href={href(LIST, { view: 'prices' })}
                className="adm-link flex items-center text-[13px]"
              >
                {vi.adminData.filterReset}
              </Link>
            </AutoForm>
            <Table cols={t.priceCols} template={PRICE_TEMPLATE}>
              {prices.items.length === 0 ? (
                <EmptyRow text={provinces.items.length ? vi.common.empty : t.provinceEmpty} />
              ) : null}
              {prices.items.map((p) => (
                <Row key={p.id} template={PRICE_TEMPLATE}>
                  <Cell first>{p.byproductName}</Cell>
                  <Cell>{p.provinceName}</Cell>
                  <Cell>{vi.catalog.deliveryPoint[p.deliveryPoint]}</Cell>
                  <Cell>{formatVndPer(BigInt(p.price), p.unit)}</Cell>
                  <Cell>
                    {p.marketMin && p.marketMax
                      ? `${groupMoneyInput(p.marketMin)} – ${formatVndPer(BigInt(p.marketMax), p.unit)}`
                      : undefined}
                  </Cell>
                  <Cell>
                    <span className="flex flex-wrap items-center gap-2">
                      {formatDate(p.effectiveOn)}
                      {p.upcoming ? <Badge tone="info">{t.upcoming}</Badge> : null}
                    </span>
                  </Cell>
                  <div />
                </Row>
              ))}
            </Table>
          </>
        ) : (
          <Table cols={t.cols} template={TEMPLATE}>
            {items.length === 0 ? <EmptyRow text={vi.common.empty} /> : null}
            {items.map((b) => (
              <Row key={b.id} template={TEMPLATE} highlight={b.id === editId || b.id === paramsId}>
                <Cell first>{b.name}</Cell>
                <Cell>{b.sourceGroup}</Cell>
                <Cell>{b.unit}</Cell>
                <Cell>
                  {b.currentParam?.avgKgPerUnit
                    ? t.perUnit(formatNumber(b.currentParam.avgKgPerUnit), b.unit.toLowerCase())
                    : undefined}
                </Cell>
                <Cell>
                  <Badge tone={b.hidden ? 'neu' : 'ok'}>
                    {b.hidden ? vi.admin.hidden : vi.admin.shown}
                  </Badge>
                </Cell>
                <ActionCell>
                  <Link href={href(LIST, { ...base, params: b.id })} className="adm-link">
                    {t.params}
                  </Link>
                  <Link href={href(LIST, { ...base, edit: b.id })} className="adm-link">
                    {vi.admin.edit}
                  </Link>
                </ActionCell>
              </Row>
            ))}
          </Table>
        )}
      </Content>
      {toast ? <Toast {...toast} closeHref={self} /> : null}
      {isNew || editing ? (
        <Drawer title={editing ? t.title2 : t.titleNew} sub={t.sub} closeHref={self}>
          <ByproductForm key={editing?.id ?? 'new'} value={editing} back={back} cancelHref={self} />
        </Drawer>
      ) : null}
      {paramsOf && history ? (
        <Drawer
          title={t.paramsTitle(paramsOf.name.toLowerCase())}
          sub={t.paramsSub}
          closeHref={self}
        >
          <ParamsForm value={paramsOf} history={history.items} back={back} cancelHref={self} />
        </Drawer>
      ) : null}
      {newPrice && provinces ? (
        <Drawer title={t.priceTitle} sub={t.priceSub} closeHref={self}>
          <PriceForm
            byproducts={all.items.filter((b) => !b.hidden)}
            provinces={provinces.items}
            back={back}
            cancelHref={self}
            today={today}
          />
        </Drawer>
      ) : null}
    </>
  );
}
