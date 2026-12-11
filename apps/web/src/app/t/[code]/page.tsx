import type { Metadata } from 'next';
import Image from 'next/image';
import { ApiClientError, publicTraceGet, type PublicTrace, type TraceStep } from '@htx/api-client';
import { formatArea, formatDate, formatNumber, vi } from '@htx/shared';
import '@/lib/api';
import { Card, Kv, Notice, PublicShell } from '@/components/public/ui';

export const metadata: Metadata = { title: vi.trace.title };

/** Số việc hiện ngay; còn lại mở bằng "Xem đủ N việc". */
const FIRST_STEPS = 5;

/**
 * TruyXuatCongKhai: người mua quét QR trên bao bì (FN-22 AC-02). Không đăng nhập, không cookie,
 * chỉ hiện dữ liệu công khai của hợp đồng. Mã đã thay hoặc hợp đồng đã hủy: "Mã đã hết hiệu lực".
 */
export default async function TracePage({ params }: PageProps<'/t/[code]'>) {
  const { code } = await params;
  let trace: PublicTrace;
  try {
    trace = (await publicTraceGet(encodeURIComponent(code), { cache: 'no-store' })).data;
  } catch (err) {
    if (err instanceof ApiClientError && err.code === 'QR_EXPIRED') {
      return (
        <PublicShell>
          <Notice tone="danger" title={vi.trace.expiredTitle} body={vi.trace.expiredBody}>
            <p className="text-sm font-bold">{code}</p>
          </Notice>
        </PublicShell>
      );
    }
    if (err instanceof ApiClientError && err.status === 404) {
      return (
        <PublicShell>
          <Notice tone="muted" title={vi.trace.notFound}>
            <p className="text-sm font-bold">{code}</p>
          </Notice>
        </PublicShell>
      );
    }
    throw err;
  }

  const t = trace;
  const season = vi.catalog.season.name(vi.catalog.seasonKind[t.seasonKind], t.seasonYear);
  const gps = t.lat && t.lng ? `${t.lat}, ${t.lng}` : undefined;
  // Lô hàng của kế hoạch vật nuôi: số con thay diện tích, ngày xuất chuồng thay ngày thu hoạch.
  const herd = t.kind === 'livestock' ? vi.trace.livestock : undefined;
  const first = t.steps.slice(0, FIRST_STEPS);
  const rest = t.steps.slice(FIRST_STEPS);

  return (
    <PublicShell>
      <div className="rounded-lg bg-primary px-4 py-6 text-white">
        <span className="rounded-full bg-surface px-2.5 py-0.5 text-xs font-bold text-primary">
          {vi.trace.verified}
        </span>
        <h1 className="mt-3 text-2xl font-extrabold tracking-tight">
          {vi.trace.heading(t.productName, t.code)}
        </h1>
        <p className="text-sm">{t.htxName}</p>
      </div>
      <Card>
        <Kv label={vi.trace.supplier} value={vi.trace.supplierValue(t.htxName, t.registrationNo)} />
        <Kv
          label={herd ? herd.area : vi.trace.area}
          value={
            herd
              ? herd.areaValue(t.address, formatNumber(String(t.headCount ?? 0)), gps)
              : vi.trace.areaValue(t.address, formatArea(t.areaHa), gps)
          }
        />
        <Kv
          label={herd ? herd.breedSeason : vi.trace.varietySeason}
          value={`${t.planName} · ${season}`}
        />
        <Kv label={vi.trace.buyer} value={t.buyerName} />
        <Kv label={vi.trace.distributor} value={t.distributorName} />
        <Kv
          label={herd ? herd.harvest : vi.trace.harvest}
          value={
            t.harvestFrom
              ? t.harvestTo && t.harvestTo !== t.harvestFrom
                ? vi.trace.range(formatDate(t.harvestFrom), formatDate(t.harvestTo))
                : formatDate(t.harvestFrom)
              : undefined
          }
        />
      </Card>
      <Card>
        <h2 className="mb-2 font-extrabold">{(herd ?? vi.trace).diary}</h2>
        {t.steps.length === 0 ? (
          <p className="text-sm text-text-muted">{vi.trace.noDiary}</p>
        ) : (
          <ol className="flex flex-col">
            {first.map((s, i) => (
              <Step key={`${s.name}-${i}`} step={s} />
            ))}
          </ol>
        )}
        {rest.length > 0 ? (
          <details className="group">
            <summary className="cursor-pointer list-none py-2 text-sm group-open:hidden">
              <span className="text-text-muted">{(herd ?? vi.trace).more(rest.length)}</span>{' '}
              <span className="font-bold text-primary">{vi.trace.showAll(t.steps.length)}</span>
            </summary>
            <ol className="flex flex-col">
              {rest.map((s, i) => (
                <Step key={`${s.name}-${i + FIRST_STEPS}`} step={s} />
              ))}
            </ol>
          </details>
        ) : null}
      </Card>
      <p className="py-2 text-center text-xs text-text-muted">{vi.trace.footer}</p>
    </PublicShell>
  );
}

function Step({ step }: { step: TraceStep }) {
  const meta = [
    formatDate(step.doneOn),
    [...step.materials, step.note].filter(Boolean).join(', ') || undefined,
    step.photos.length > 0 ? vi.trace.hasPhotos : undefined,
  ].filter(Boolean);
  return (
    <li className="relative border-l-2 border-primary-border py-2 pl-4">
      <span aria-hidden className="absolute top-3 -left-[7px] size-3 rounded-full bg-primary" />
      <p className="font-bold">{step.name}</p>
      <p className="text-sm text-text-muted">{meta.join(' · ')}</p>
      {step.photos.length > 0 ? (
        <div className="mt-2 flex gap-2 overflow-x-auto">
          {step.photos.map((src) => (
            // Ảnh là link có hạn từ kho ảnh: không qua bộ tối ưu ảnh của Next (unoptimized).
            <Image
              key={src}
              src={src}
              alt={step.name}
              width={80}
              height={80}
              unoptimized
              className="size-20 flex-none rounded-md object-cover"
            />
          ))}
        </div>
      ) : null}
    </li>
  );
}
