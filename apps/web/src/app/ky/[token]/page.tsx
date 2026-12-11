import type { Metadata } from 'next';
import { ApiClientError, publicContractGet, type PublicContract } from '@htx/api-client';
import { formatDate, formatNumber, formatVnd, formatVndPer, vi } from '@htx/shared';
import '@/lib/api';
import { Badge, Card, Kv, Notice, PublicShell } from '@/components/public/ui';
import { CancelForm, SignForm } from './sign-form';

export const metadata: Metadata = { robots: { index: false, follow: false } };

/**
 * Trang bên mua mở từ link trong email (FN-21 B5, AC-02, G6-11): ký hợp đồng hoặc xác nhận hủy.
 * Công khai, không dùng cookie; gọi API từ server. Link hết hạn, đã thay hoặc sai: trang LINK_EXPIRED.
 */
export default async function BuyerSignPage({ params }: PageProps<'/ky/[token]'>) {
  const { token } = await params;
  let contract: PublicContract;
  try {
    contract = (await publicContractGet(token, { cache: 'no-store' })).data;
  } catch (err) {
    if (err instanceof ApiClientError && (err.code === 'LINK_EXPIRED' || err.status === 404)) {
      return (
        <PublicShell>
          <Notice tone="danger" title={vi.buyerSign.expiredTitle} body={vi.error.LINK_EXPIRED} />
        </PublicShell>
      );
    }
    throw err;
  }

  if (contract.done) return <Done contract={contract} />;

  const cancel = contract.purpose === 'cancel';
  return (
    <PublicShell>
      <header>
        <h1 className="text-2xl font-extrabold tracking-tight">
          {cancel ? vi.buyerSign.cancelTitle(contract.code) : vi.buyerSign.title(contract.code)}
        </h1>
        <p className="text-sm text-text-muted">
          {cancel ? vi.buyerSign.cancelSub(contract.htxName) : vi.buyerSign.sub}
        </p>
      </header>
      <Card>
        <ContractKv contract={contract} />
        {cancel ? <Kv label={vi.buyerSign.cancelReason} value={contract.cancelReason} /> : null}
      </Card>
      {cancel ? null : (
        <Card className="flex items-center justify-between gap-2">
          <div>
            <p className="font-extrabold">{vi.buyerSign.sellerBlock(contract.htxName)}</p>
            {contract.sellerSignerName ? (
              <p className="text-sm text-text-muted">{contract.sellerSignerName}</p>
            ) : null}
          </div>
          <Badge tone={contract.sellerSigned ? 'ok' : 'wait'}>
            {contract.sellerSigned ? vi.buyerSign.signed : vi.buyerSign.notSigned}
          </Badge>
        </Card>
      )}
      <Card>
        {cancel ? (
          <CancelForm token={token} email={contract.emailMasked} />
        ) : (
          <SignForm token={token} email={contract.emailMasked} buyerName={contract.buyerName} />
        )}
      </Card>
    </PublicShell>
  );
}

function ContractKv({ contract: c }: { contract: PublicContract }) {
  return (
    <>
      <Kv label={vi.buyerSign.seller} value={c.htxName} />
      <Kv label={vi.buyerSign.buyer} value={c.buyerName} />
      <Kv label={vi.buyerSign.distributor} value={c.distributorName} />
      <Kv
        label={vi.buyerSign.goods}
        value={vi.buyerSign.goodsValue(
          c.productName,
          formatNumber(c.qty),
          c.unit,
          formatVndPer(BigInt(c.price), c.priceUnit),
        )}
      />
      <Kv label={vi.buyerSign.value} value={formatVnd(BigInt(c.amount))} />
      <Kv
        label={vi.buyerSign.delivery}
        value={vi.trace.range(formatDate(c.deliverFrom), formatDate(c.deliverTo))}
      />
    </>
  );
}

function Done({ contract: c }: { contract: PublicContract }) {
  if (c.purpose === 'cancel') {
    return (
      <PublicShell>
        <Notice
          tone="muted"
          title={vi.buyerSign.cancelledTitle}
          body={vi.buyerSign.cancelledSub(c.code)}
        />
      </PublicShell>
    );
  }
  const both = c.status === 'signed' || c.status === 'completed';
  return (
    <PublicShell>
      <Notice
        tone="ok"
        title={vi.buyerSign.doneTitle}
        body={both ? vi.buyerSign.doneBoth(c.code) : vi.buyerSign.doneWaiting(c.code)}
      >
        {both && c.effectiveOn ? (
          <p className="text-sm font-bold text-primary">
            {vi.buyerSign.effective(formatDate(c.effectiveOn))}
          </p>
        ) : null}
      </Notice>
      <Card>
        <Kv
          label={vi.buyerSign.seller}
          value={[c.htxName, c.sellerSignerName].filter(Boolean).join(' · ')}
        />
        <Kv
          label={vi.buyerSign.buyer}
          value={[c.buyerName, c.buyerSignerName].filter(Boolean).join(' · ')}
        />
        <Kv label={vi.buyerSign.distributor} value={c.distributorName} />
        <Kv label={vi.buyerSign.value} value={formatVnd(BigInt(c.amount))} />
      </Card>
      {both ? <p className="text-center text-sm text-text-muted">{vi.buyerSign.pdfSent}</p> : null}
    </PublicShell>
  );
}
