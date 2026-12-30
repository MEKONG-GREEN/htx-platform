import { describe, expect, it } from 'vitest';
import type { PendingOp } from './pendingOps';
import { waitingIssues, waitingReceipts } from './waitingSlips';

const materials = [{ id: 'm1', name: 'Phân NPK', unit: 'bao' }];
const suppliers = [{ id: 'c1', name: 'Đại lý Hòa Bình' }];
const op = (id: string, path: string, body: unknown, status: PendingOp['status'] = 'pending') =>
  ({
    id,
    method: 'POST',
    path,
    body: JSON.stringify(body),
    status,
    createdAt: '2026-12-28T01:00:00Z',
  }) as PendingOp;
const receipt = (id: string, over: Record<string, unknown> = {}) => ({
  id,
  receivedOn: '2026-12-28',
  source: 'purchase',
  supplierId: 'c1',
  lines: [{ materialId: 'm1', qty: '2.5', unitPrice: '400000' }],
  ...over,
});
const RECEIPTS = '/v1/inventory/receipts';
const all = { q: '', tab: null };

describe('phiếu nhập lập lúc mất mạng', () => {
  it('hiện tên, tiền, nhãn chờ; phiếu mới lập nằm trước', () => {
    const rows = waitingReceipts(
      [op('o1', RECEIPTS, receipt('r1')), op('o2', RECEIPTS, receipt('r2'), 'failed')],
      { materials, suppliers },
      all,
    );
    expect(rows.map((r) => [r.id, r.waiting.state])).toEqual([
      ['r2', 'failed'],
      ['r1', 'waiting'],
    ]);
    expect(rows[1]).toMatchObject({
      supplierName: 'Đại lý Hòa Bình',
      lines: [{ materialName: 'Phân NPK', qty: '2.5', unit: 'bao' }],
      total: '1000000',
    });
  });

  it('lọc theo tab, tìm không dấu; bỏ qua thao tác khác', () => {
    const ops = [
      op('o1', RECEIPTS, receipt('r1')),
      op('o2', RECEIPTS, receipt('r2', { source: 'supplied', supplierId: undefined })),
      op('o3', `${RECEIPTS}/r1/photos`, { id: 'a1' }),
    ];
    const ids = (f: Parameters<typeof waitingReceipts>[2]) =>
      waitingReceipts(ops, { materials, suppliers }, f).map((r) => r.id);
    expect(ids(all)).toEqual(['r2', 'r1']);
    expect(ids({ q: '', tab: 'purchase' })).toEqual(['r1']);
    expect(ids({ q: '', tab: 'supplied' })).toEqual(['r2']);
    expect(ids({ q: 'hoa binh', tab: null })).toEqual(['r1']);
  });
});

describe('phiếu xuất lập lúc mất mạng', () => {
  const names = {
    materials,
    plans: [{ id: 'p1', name: 'Lúa OM18', steps: [{ id: 's1', name: 'Bón thúc' }] }],
    staff: [{ id: 'n1', name: 'Lê Thị Hoa' }],
  };
  const lines = [{ materialId: 'm1', qty: '3', unitPrice: '100000' }];
  const plan = {
    id: 'x1',
    issuedOn: '2026-12-28',
    purpose: 'plan',
    planId: 'p1',
    stepId: 's1',
    staffId: 'n1',
    lines,
  };
  const sale = {
    id: 'x2',
    issuedOn: '2026-12-28',
    purpose: 'sale',
    staffId: 'n1',
    payment: 'debt',
    lines,
  };
  const ops = [op('o1', '/v1/inventory/issues', plan), op('o2', '/v1/inventory/issues', sale)];

  it('cho kế hoạch thì ghi tên kế hoạch, bước; bán thì ghi người mua, tiền', () => {
    const rows = waitingIssues(ops, names, { q: '', purpose: null });
    expect(rows[1]).toMatchObject({ target: 'Lúa OM18', stepName: 'Bón thúc', total: null });
    expect(rows[0]).toMatchObject({ target: 'Lê Thị Hoa', total: '300000', payment: 'debt' });
  });

  it('lọc theo mục đích và từ khóa', () => {
    expect(waitingIssues(ops, names, { q: '', purpose: 'sale' }).map((x) => x.id)).toEqual(['x2']);
    expect(waitingIssues(ops, names, { q: 'om18', purpose: null }).map((x) => x.id)).toEqual([
      'x1',
    ]);
  });
});
