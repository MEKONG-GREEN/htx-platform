import Link from 'next/link';
import {
  adminCatalogListCropGroups,
  adminCatalogListMachineTypes,
  adminCatalogListMaterials,
} from '@htx/api-client';
import {
  ENUMS,
  type MachineDomain,
  type MaterialGroup,
  formatNumber,
  formatVndPer,
  vi,
} from '@htx/shared';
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
import { MachineForm, MaterialForm } from './material-forms';

const t = vi.catalog.material;
const c = vi.catalog;
const LIST = '/admin/catalog/materials';
const TEMPLATE = 'minmax(0,1.4fr) repeat(5,minmax(0,1fr)) 120px';
const MACHINE_TEMPLATE = 'minmax(0,1.4fr) repeat(5,minmax(0,1fr)) 120px';

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/** FN-03 Vật tư, loại máy: hai tab, tìm theo tên; loại máy lọc theo lĩnh vực Trồng trọt / Chăn nuôi. */
export default async function MaterialsPage({
  searchParams,
}: PageProps<'/admin/catalog/materials'>) {
  const sp = await searchParams;
  const machines = one(sp.tab) === 'machines';
  const tab = machines ? 'machines' : undefined;
  const q = one(sp.q);
  const groupParam = one(sp.group);
  const group = (ENUMS.materialGroup as readonly string[]).includes(groupParam ?? '')
    ? (groupParam as MaterialGroup)
    : undefined;
  const domainParam = one(sp.domain);
  const domain =
    machines && (ENUMS.machineDomain as readonly string[]).includes(domainParam ?? '')
      ? (domainParam as MachineDomain)
      : undefined;
  const page = Math.max(1, Number(one(sp.page)) || 1);
  const [materials, machineTypes, cropGroups] = await Promise.all([
    load((o) => adminCatalogListMaterials(machines ? { pageSize: 1 } : { group, q, page }, o)),
    load((o) => adminCatalogListMachineTypes(machines ? { domain, q, page } : { pageSize: 1 }, o)),
    load((o) => adminCatalogListCropGroups(o)),
  ]);
  const groupName = new Map(cropGroups.items.map((g) => [g.code, g.name]));
  const base = { tab, group, domain, q, page: page > 1 ? page : undefined };
  const self = href(LIST, base);
  const back = queryString(base);
  const editId = one(sp.edit);
  const isNew = one(sp.new) === '1';

  const done = one(sp.done);
  const n = one(sp.n) ?? '';
  const toast =
    done === 'created'
      ? { title: t.doneCreated(n), next: [t.doneNext] }
      : done === 'saved'
        ? { title: t.doneSaved(n) }
        : done === 'machine'
          ? { title: t.machineDone(n) }
          : done === 'hidden'
            ? { title: t.doneHidden(n) }
            : done === 'shown'
              ? { title: t.doneShown(n) }
              : undefined;

  const list = machines ? machineTypes : materials;
  const machineCount = (machineTypes.counts?.crop ?? 0) + (machineTypes.counts?.livestock ?? 0);
  return (
    <>
      <PageTop title={t.title} />
      <Content>
        <Toolbar>
          <SearchBox
            placeholder={machines ? t.searchMachine : t.search}
            value={q}
            keep={{ tab, group, domain }}
          />
          <TabLink href={LIST} on={!machines}>
            {t.tabMaterial} {materials.total}
          </TabLink>
          <TabLink href={href(LIST, { tab: 'machines' })} on={machines}>
            {t.tabMachine} {machines ? machineCount : machineTypes.total}
          </TabLink>
          <Spacer />
          <Link href={href(LIST, { ...base, new: 1 })} className="adm-btn">
            {machines ? t.addMachine : t.add}
          </Link>
        </Toolbar>
        {machines ? (
          <Toolbar>
            <TabLink href={href(LIST, { tab, q })} on={!domain}>
              {t.allDomains} {machineCount}
            </TabLink>
            {ENUMS.machineDomain.map((d) => (
              <TabLink key={d} href={href(LIST, { tab, domain: d, q })} on={domain === d}>
                {c.machineDomain[d]} {machineTypes.counts?.[d] ?? 0}
              </TabLink>
            ))}
          </Toolbar>
        ) : (
          <Toolbar>
            <TabLink href={href(LIST, { q })} on={!group}>
              {vi.catalog.variety.all}
            </TabLink>
            {ENUMS.materialGroup.map((g) => (
              <TabLink key={g} href={href(LIST, { group: g, q })} on={group === g}>
                {c.materialGroup[g]}
              </TabLink>
            ))}
          </Toolbar>
        )}
        <Table
          cols={machines ? t.machineCols : t.cols}
          template={machines ? MACHINE_TEMPLATE : TEMPLATE}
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
          {machines
            ? machineTypes.items.map((m) => (
                <Row key={m.id} template={MACHINE_TEMPLATE} highlight={m.id === editId}>
                  <Cell first>{m.name}</Cell>
                  <Cell>{c.machineDomain[m.domain]}</Cell>
                  <Cell>{c.farmingStage[m.farmingStage]}</Cell>
                  <Cell>
                    {m.domain === 'livestock'
                      ? undefined
                      : m.allCrops
                        ? t.allCrops
                        : m.cropGroups.map((g) => groupName.get(g) ?? g).join(', ')}
                  </Cell>
                  <Cell>{c.workUnit[m.workUnit]}</Cell>
                  <Cell>
                    <Badge tone={m.hidden ? 'neu' : 'ok'}>
                      {m.hidden ? vi.admin.hidden : vi.admin.shown}
                    </Badge>
                  </Cell>
                  <ActionCell>
                    <Link href={href(LIST, { ...base, edit: m.id })} className="adm-link">
                      {vi.admin.edit}
                    </Link>
                  </ActionCell>
                </Row>
              ))
            : materials.items.map((m) => (
                <Row key={m.id} template={TEMPLATE} highlight={m.id === editId}>
                  <Cell first>{m.name}</Cell>
                  <Cell>{c.materialGroup[m.group]}</Cell>
                  <Cell>{m.kgPerUnit ? t.unitKg(m.unit, formatNumber(m.kgPerUnit)) : m.unit}</Cell>
                  <Cell>
                    {m.referencePrice ? formatVndPer(BigInt(m.referencePrice), m.unit) : undefined}
                  </Cell>
                  <Cell>{m.minStock ? `${formatNumber(m.minStock)} ${m.unit}` : undefined}</Cell>
                  <Cell>
                    <Badge tone={m.hidden ? 'neu' : 'ok'}>
                      {m.hidden ? vi.admin.hidden : vi.admin.shown}
                    </Badge>
                  </Cell>
                  <ActionCell>
                    <Link href={href(LIST, { ...base, edit: m.id })} className="adm-link">
                      {vi.admin.edit}
                    </Link>
                  </ActionCell>
                </Row>
              ))}
        </Table>
      </Content>
      {toast ? <Toast {...toast} closeHref={self} /> : null}
      {machines && (isNew || editId) ? (
        <Drawer
          title={editId ? t.machineTitle : t.machineTitleNew}
          sub={t.machineSub}
          closeHref={self}
        >
          <MachineForm
            key={editId ?? 'new'}
            value={machineTypes.items.find((m) => m.id === editId)}
            cropGroups={cropGroups.items}
            defaultDomain={domain}
            back={back}
            cancelHref={self}
          />
        </Drawer>
      ) : null}
      {!machines && (isNew || editId) ? (
        <Drawer title={editId ? t.title2 : t.titleNew} sub={t.sub} closeHref={self}>
          <MaterialForm
            key={editId ?? 'new'}
            value={materials.items.find((m) => m.id === editId)}
            back={back}
            cancelHref={self}
          />
        </Drawer>
      ) : null}
    </>
  );
}
