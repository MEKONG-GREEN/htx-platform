import Link from 'next/link';
import { adminCatalogListLandTypes } from '@htx/api-client';
import { formatDate, vi } from '@htx/shared';
import {
  ActionCell,
  Badge,
  Cell,
  Content,
  Drawer,
  EmptyRow,
  PageTop,
  Row,
  Spacer,
  Table,
  Toast,
  Toolbar,
} from '@/components/admin/ui';
import { href, load } from '@/lib/admin';
import { LandTypeForm } from './land-type-form';

const t = vi.catalog.landType;
const LIST = '/admin/catalog/land-types';
const TEMPLATE = 'minmax(0,2fr) minmax(0,1fr) minmax(0,1fr) 120px';

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/** Loại đất (Q-07): danh mục dùng chung, HTX chọn khi khai báo diện tích và thửa (FN-12). */
export default async function LandTypesPage({
  searchParams,
}: PageProps<'/admin/catalog/land-types'>) {
  const sp = await searchParams;
  const list = await load((o) => adminCatalogListLandTypes(o));
  const editId = one(sp.edit);
  const isNew = one(sp.new) === '1';
  const done = one(sp.done);
  const n = one(sp.n) ?? '';
  const toast =
    done === 'created'
      ? { title: t.doneCreated(n) }
      : done === 'saved'
        ? { title: t.doneSaved(n) }
        : done === 'hidden'
          ? { title: t.doneHidden(n) }
          : done === 'shown'
            ? { title: t.doneShown(n) }
            : undefined;

  return (
    <>
      <PageTop title={t.title} />
      <Content>
        <Toolbar>
          <Spacer />
          <Link href={href(LIST, { new: 1 })} className="adm-btn">
            {t.add}
          </Link>
        </Toolbar>
        <Table cols={t.cols} template={TEMPLATE}>
          {list.items.length === 0 ? <EmptyRow text={vi.common.empty} /> : null}
          {list.items.map((l) => (
            <Row key={l.id} template={TEMPLATE} highlight={l.id === editId}>
              <Cell first>{l.name}</Cell>
              <Cell>
                <Badge tone={l.hidden ? 'neu' : 'ok'}>
                  {l.hidden ? vi.admin.hidden : vi.admin.shown}
                </Badge>
              </Cell>
              <Cell>{formatDate(l.updatedAt)}</Cell>
              <ActionCell>
                <Link href={href(LIST, { edit: l.id })} className="adm-link">
                  {vi.admin.edit}
                </Link>
              </ActionCell>
            </Row>
          ))}
        </Table>
      </Content>
      {toast ? <Toast {...toast} closeHref={LIST} /> : null}
      {isNew || editId ? (
        <Drawer title={editId ? t.title2 : t.titleNew} sub={t.sub} closeHref={LIST}>
          <LandTypeForm
            key={editId ?? 'new'}
            value={list.items.find((l) => l.id === editId)}
            back=""
            cancelHref={LIST}
          />
        </Drawer>
      ) : null}
    </>
  );
}
