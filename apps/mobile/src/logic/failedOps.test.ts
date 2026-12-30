import type { DiaryStepList, HarvestOverview } from '@htx/api-client';
import { vi } from '@htx/shared';
import { describe, expect, it } from 'vitest';
import {
  failedOpenTarget,
  failedTitle,
  redoChange,
  redoIssue,
  redoReceipt,
  redoTarget,
  type FailedOp,
} from './failedOps';

const op = (method: FailedOp['method'], path: string, body: unknown = {}): FailedOp => ({
  id: 'op1',
  method,
  path,
  body: JSON.stringify(body),
});
const saved = {
  steps: [{ plan: { id: 'p1' }, steps: [{ id: 's1' }] }] as unknown as DiaryStepList[],
  harvests: [{ plan: { id: 'p2' }, items: [{ id: 'b1' }] }] as unknown as HarvestOverview[],
};
const confirm = (...ids: string[]) =>
  op('POST', '/v1/diary/confirmations', {
    doneOn: '2026-12-20',
    items: ids.map((stepId) => ({ stepId, areaHa: '1', materials: [], machines: [] })),
  });

describe('mục bị từ chối: form mở lại để sửa', () => {
  it.each([
    [confirm('s1'), { pathname: '/NKVu', params: { planId: 'p1', step: 's1', redo: 'op1' } }],
    [
      op('PUT', '/v1/diary/steps/s1'),
      { pathname: '/SuaNhatKy', params: { id: 's1', redo: 'op1' } },
    ],
    [
      op('POST', '/v1/harvests', { id: 'b9', planId: 'p2', harvestedOn: '2026-12-20' }),
      { pathname: '/KhaiBaoSanLuong', params: { planId: 'p2', redo: 'op1' } },
    ],
    [
      op('PUT', '/v1/harvests/b1', { harvestedOn: '2026-12-20' }),
      { pathname: '/SuaSanLuong', params: { planId: 'p2', id: 'b1', redo: 'op1' } },
    ],
    [
      op('POST', '/v1/sales/collections', { id: 't1', appointmentOn: '2026-12-20' }),
      { pathname: '/ThuGom', params: { redo: 'op1' } },
    ],
    [op('POST', '/v1/inventory/receipts'), { pathname: '/PhieuNhap', params: { redo: 'op1' } }],
    [op('POST', '/v1/inventory/issues'), { pathname: '/PhieuXuat', params: { redo: 'op1' } }],
  ])('%o', (item, target) => {
    expect(redoTarget(item, saved)).toEqual(target);
  });

  it('không có form sửa, máy không còn kế hoạch, hay xác nhận nhiều bước một lần: không mở', () => {
    expect(redoTarget(op('POST', '/v1/links/l1/decision'), saved)).toBeNull();
    expect(redoTarget(confirm('s2'), saved)).toBeNull();
    expect(redoTarget(confirm('s1', 's3'), saved)).toBeNull();
  });

  it('nội dung đã nhập chỉ lấy đúng loại', () => {
    expect(redoChange(confirm('s1'), 'stepDone')).toMatchObject({
      stepId: 's1',
      doneOn: '2026-12-20',
    });
    expect(redoChange(confirm('s1'), 'ticketNew')).toBeUndefined();
    expect(redoChange(undefined, 'stepDone')).toBeUndefined();
    const receipt = op('POST', '/v1/inventory/receipts', { id: 'r1' });
    expect(redoReceipt(receipt)).toMatchObject({ id: 'r1' });
    expect(redoIssue(receipt)).toBeUndefined();
  });
});

describe('tên mục bị từ chối', () => {
  it('theo chức năng, có ngày khi biết', () => {
    const t = vi.failedOps.kind;
    expect(failedTitle(confirm('s1'))).toBe(vi.review.kind.stepDone);
    expect(
      failedTitle(op('POST', '/v1/harvests', { id: 'b', planId: 'p', harvestedOn: '2026-12-20' })),
    ).toBe(t.harvestNew('20/12/2026'));
    expect(failedTitle(op('POST', '/v1/inventory/receipts'))).toBe(t.receipt);
    expect(failedTitle(op('POST', '/v1/inventory/receipts/r1/photos'))).toBe(t.photo);
    expect(failedTitle(op('POST', '/v1/diary/steps/s1/photos', { id: 'a1' }))).toBe(t.photo);
    expect(failedTitle(op('POST', '/v1/khong-ro'))).toBe(vi.review.kind.other);
  });

  it('mục không có form sửa thì mở được bản ghi nếu biết', () => {
    expect(
      failedOpenTarget(op('POST', '/v1/sales/collections/t1/steps/2', { doneOn: '2026-12-20' })),
    ).not.toBeNull();
    expect(failedOpenTarget(op('POST', '/v1/links/l1/decision'))).toBeNull();
  });
});
