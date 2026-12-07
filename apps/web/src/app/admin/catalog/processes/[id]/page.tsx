import Link from 'next/link';
import { notFound } from 'next/navigation';
import {
  ApiClientError,
  type MachineType,
  type Material,
  adminCatalogGetProcess,
  adminCatalogListMachineTypes,
  adminCatalogListMaterials,
} from '@htx/api-client';
import { formatDate, formatNumber, vi } from '@htx/shared';
import { Badge, Content, Drawer, PageTop, Spacer, Toast } from '@/components/admin/ui';
import { dangerButton } from '@/components/admin/form';
import { href, load } from '@/lib/admin';
import { closeProcess, publishProcess } from '../actions';
import { StepForm } from '../process-forms';
import { STATUS_TONE } from '../status';

const t = vi.catalog.process;

function one(v: string | string[] | undefined): string | undefined {
  return Array.isArray(v) ? v[0] : v;
}

/** Đọc hết danh mục đang hiện (API phân trang tối đa 100 dòng). */
async function all<T>(
  fetch: (page: number) => Promise<{ items: T[]; total: number; pageSize: number }>,
): Promise<T[]> {
  const out: T[] = [];
  for (let page = 1; ; page++) {
    const res = await fetch(page);
    out.push(...res.items);
    if (out.length >= res.total || res.items.length === 0) return out;
  }
}

/** Chi tiết quy trình: giai đoạn, bước của bản mới nhất; sửa bước trong drawer; phát hành, đóng. */
export default async function ProcessPage({
  params,
  searchParams,
}: PageProps<'/admin/catalog/processes/[id]'>) {
  const { id } = await params;
  const sp = await searchParams;
  const self = `/admin/catalog/processes/${id}`;
  let p;
  try {
    p = await load((o) => adminCatalogGetProcess(id, o));
  } catch (err) {
    if (err instanceof ApiClientError && err.status === 404) notFound();
    throw err;
  }

  const stepParam = one(sp.step);
  const stageParam = Number(one(sp.stage) ?? 0);
  const flat = p.stages.flatMap((st, si) => st.steps.map((step, sj) => ({ step, si, sj })));
  const total = flat.length;
  const editing = stepParam && stepParam !== 'new' ? flat[Number(stepParam)] : undefined;
  const adding = stepParam === 'new' && p.stages[stageParam] !== undefined;
  const editable = p.status !== 'closed';

  let materials: Material[] = [];
  let machines: MachineType[] = [];
  if (editable && (editing || adding)) {
    [materials, machines] = await Promise.all([
      all((page) => load((o) => adminCatalogListMaterials({ page, pageSize: 100 }, o))),
      all((page) => load((o) => adminCatalogListMachineTypes({ page, pageSize: 100 }, o))),
    ]);
    materials = materials.filter((m) => !m.hidden);
    machines = machines.filter((m) => !m.hidden);
  }

  const done = one(sp.done);
  const v = Number(one(sp.v));
  const toast =
    done === 'version'
      ? {
          title: t.doneSaved(p.code, v),
          sub: t.steps(total),
          next: [t.doneSavedNext(v), t.doneSavedNext2(v - 1)],
        }
      : done === 'draft'
        ? { title: t.doneDraft(p.code), sub: t.steps(total) }
        : done === 'published'
          ? { title: t.donePublished(p.code), next: [t.publishNote] }
          : done === 'created'
            ? { title: t.doneCreated(p.code), next: [t.doneCreatedNext] }
            : done === 'closed'
              ? { title: t.doneClosed(p.code) }
              : undefined;

  let n = 0;
  return (
    <>
      <PageTop title={t.title} />
      <Content>
        <Link href="/admin/catalog/processes" className="adm-link text-[13px]">
          {t.back}
        </Link>
        <div className="flex items-center gap-4 rounded-lg bg-surface px-[18px] py-4 shadow-sm">
          <div className="flex flex-1 flex-col leading-snug">
            <b className="text-lg">{p.code}</b>
            <span className="text-[13px] text-text-muted">
              {t.cropVariety(p.cropName, p.varietyName)} · {t.versionSub(p.version, p.published)} ·{' '}
              {t.steps(total)}
            </span>
          </div>
          <Badge tone={STATUS_TONE[p.status]}>{vi.catalog.processStatus[p.status]}</Badge>
          {editable && !p.published ? (
            <form action={publishProcess}>
              <input type="hidden" name="id" value={p.id} />
              <button className="adm-btn" title={t.publishNote}>
                {t.publish}
              </button>
            </form>
          ) : null}
          {p.status === 'active' ? (
            <form action={closeProcess}>
              <input type="hidden" name="id" value={p.id} />
              <button className={dangerButton} title={t.closeNote}>
                {t.closeProcess}
              </button>
            </form>
          ) : null}
        </div>
        <div className="grid min-h-0 grid-cols-[1fr_240px] gap-3.5">
          <div className="flex flex-col gap-3.5">
            {p.stages.map((st, si) => (
              <section key={si} className="overflow-hidden rounded-lg bg-surface shadow-sm">
                <div className="flex items-center gap-2.5 bg-surface-alt px-4 py-2.5">
                  <span className="flex size-7 items-center justify-center rounded-md bg-primary text-[11px] font-extrabold text-surface">
                    {si + 1}
                  </span>
                  <b>{st.name}</b>
                  <span className="text-[13px] text-text-muted">{t.steps(st.steps.length)}</span>
                  <Spacer />
                  {editable ? (
                    <Link
                      href={href(self, { step: 'new', stage: si })}
                      className="adm-link text-[13px]"
                    >
                      {t.addStep}
                    </Link>
                  ) : null}
                </div>
                {st.steps.length === 0 ? (
                  <p className="px-4 py-3 text-[13px] text-text-muted">{t.noSteps}</p>
                ) : null}
                {st.steps.map((step) => {
                  const i = n++;
                  return (
                    <div
                      key={i}
                      className={`grid grid-cols-[48px_1fr_120px_auto] items-start gap-3 border-t border-divider px-4 py-3 ${
                        editing && i === Number(stepParam) ? 'bg-row-highlight' : ''
                      }`}
                    >
                      <span className="text-[13px] font-bold text-text-muted">
                        {t.step} {i + 1}
                      </span>
                      <div className="flex min-w-0 flex-col gap-0.5">
                        <b>{step.name}</b>
                        <span className="text-[13px] text-text-secondary">{step.guide}</span>
                        <span className="text-[13px] text-text-muted">
                          {[
                            ...step.materials.map(
                              (m) =>
                                `${m.materialName ?? ''} · ${formatNumber(m.qtyPerHa)} ${m.unit ?? ''}/ha`,
                            ),
                            step.machineTypeName,
                            step.photoRequired ? t.photo : undefined,
                          ]
                            .filter(Boolean)
                            .join(' · ')}
                        </span>
                      </div>
                      <span className="text-[13px] font-bold">{t.day(step.dayOffset)}</span>
                      {editable ? (
                        <Link href={href(self, { step: i })} className="adm-link">
                          {vi.admin.edit}
                        </Link>
                      ) : (
                        <span />
                      )}
                    </div>
                  );
                })}
              </section>
            ))}
          </div>
          <aside className="flex flex-col gap-2 self-start rounded-lg bg-surface px-[18px] py-4 shadow-sm">
            <h3 className="m-0 text-[15px] font-bold">{t.versions}</h3>
            {p.versions.map((ver) => (
              <div
                key={ver.version}
                className="flex gap-2 border-t border-divider pt-2 text-[13px] first-of-type:border-t-0"
              >
                <b>{t.version(ver.version)}</b>
                <span className="text-text-muted">
                  {ver.publishedAt ? t.publishedAt(formatDate(ver.publishedAt)) : t.draft}
                </span>
              </div>
            ))}
          </aside>
        </div>
      </Content>
      {toast ? <Toast {...toast} closeHref={self} /> : null}
      {editable && (editing || adding) ? (
        <Drawer
          title={editing ? t.stepTitle : t.stepTitleNew}
          sub={
            editing ? t.stepSub(p.code, Number(stepParam) + 1, total) : p.stages[stageParam]?.name
          }
          closeHref={self}
        >
          <StepForm
            key={stepParam}
            processId={p.id}
            baseVersion={p.version}
            published={p.published}
            stages={p.stages.map((s) => s.name)}
            stageIndex={editing ? editing.si : stageParam}
            stepIndex={editing?.sj}
            step={editing?.step}
            materials={materials}
            machines={machines}
            cancelHref={self}
          />
        </Drawer>
      ) : null}
    </>
  );
}
