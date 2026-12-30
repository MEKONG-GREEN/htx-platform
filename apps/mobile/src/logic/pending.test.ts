import type {
  CollectionList,
  CollectionMemberOption,
  CollectionTicket,
  DiaryStep,
  DiaryStepDetail,
  DiaryStepList,
  HarvestOverview,
  WeighBatch,
} from '@htx/api-client';
import { describe, expect, it } from 'vitest';
import type { OpStatus } from './outboxRefs';
import { heldIds, photoIdOf } from './outboxRefs';
import {
  countedSamples,
  enoughSamples,
  localTicket,
  NO_NAMES,
  overlayCollections,
  overlayHarvest,
  overlayStepDetail,
  overlaySteps,
  overlayTicket,
  overlayWeigh,
} from './pending';
import { covers, keptAfterSend, type PendingOp } from './pendingOps';
import { nextRoll } from './sales';

let seq = 0;
const op = (
  method: string,
  path: string,
  body: unknown,
  status: OpStatus = 'pending',
): PendingOp => ({
  id: `op${++seq}`,
  method,
  path,
  body: JSON.stringify(body),
  status,
  createdAt: '2026-12-20T01:00:00.000Z',
});

const ME = 'Nguyễn Văn A';
const work = { areaHa: '1.5', materials: [], machines: [], deviation: false };
const confirm = (stepId: string, status?: OpStatus) =>
  op(
    'POST',
    '/v1/diary/confirmations',
    { doneOn: '2026-12-20', items: [{ stepId, ...work }] },
    status,
  );
const photo = (stepId: string, status?: OpStatus) =>
  op('POST', `/v1/diary/steps/${stepId}/photos`, { id: 'a1' }, status);

const step = (id: string, over: Partial<DiaryStep> = {}): DiaryStep =>
  ({
    id,
    updatedAt: 'T',
    status: 'pending',
    photoCount: 0,
    materials: [],
    machines: [],
    ...over,
  }) as DiaryStep;
const stepList = (...steps: DiaryStep[]): DiaryStepList =>
  ({
    plan: { id: 'p1', doneCount: 0, stepCount: steps.length },
    steps,
  }) as unknown as DiaryStepList;

describe('nhật ký đang chờ gửi', () => {
  it('bước đã xác nhận trên máy hiện là đã làm, khóa sửa, giữ mốc updatedAt của máy chủ', () => {
    const v = overlaySteps(stepList(step('s1'), step('s2')), [confirm('s1')], ME, NO_NAMES);
    expect(v.steps[0]).toMatchObject({
      status: 'confirmed',
      doneOn: '2026-12-20',
      areaHa: '1.5',
      confirmedByName: ME,
      updatedAt: 'T',
      waiting: { state: 'waiting', locked: true },
    });
    expect(v.steps[1]?.waiting).toBeUndefined();
    expect(v.plan.doneCount).toBe(1);
  });

  it('bước bị từ chối vẫn là chưa làm, để nhập lại', () => {
    const v = overlaySteps(stepList(step('s1')), [confirm('s1', 'failed')], ME, NO_NAMES);
    expect(v.steps[0]).toMatchObject({ status: 'pending', waiting: { state: 'failed' } });
    expect(v.plan.doneCount).toBe(0);
  });

  it('nhập lại sau khi bị từ chối thì hiện "Chờ gửi", không còn "Chưa gửi được"', () => {
    const ops = [confirm('s1', 'failed'), confirm('s1')];
    const v = overlaySteps(stepList(step('s1')), ops, ME, NO_NAMES);
    expect(v.steps[0]).toMatchObject({ status: 'confirmed', waiting: { state: 'waiting' } });
  });

  it('máy chủ đã xác nhận thì không đè nội dung máy chủ', () => {
    const server = step('s1', { status: 'confirmed', doneOn: '2026-12-01' });
    const v = overlaySteps(stepList(server), [confirm('s1')], ME, NO_NAMES);
    expect(v.steps[0]).toEqual(server);
  });

  it('ảnh trên máy tính vào bước bắt buộc ảnh ở danh sách, không tính hai lần ở chi tiết', () => {
    const s = step('s1', { photoRequired: true });
    expect(overlaySteps(stepList(s), [photo('s1')], ME, NO_NAMES).steps[0]?.photoCount).toBe(1);
    expect(
      overlaySteps(stepList(s), [photo('s1', 'failed')], ME, NO_NAMES).steps[0]?.photoCount,
    ).toBe(0);
    const d = { plan: {}, step: s, photos: [] } as unknown as DiaryStepDetail;
    expect(overlayStepDetail(d, [photo('s1')], ME, NO_NAMES).step.photoCount).toBe(0);
  });

  const undo = (status?: OpStatus) =>
    op('POST', '/v1/diary/steps/s1/unconfirm', { baseUpdatedAt: 'T' }, status);
  const done = step('s1', { status: 'confirmed', doneOn: '2026-12-01', areaHa: '1' });

  it('bỏ xác nhận đã gửi: bản lưu cũ không làm bước hiện lại là đã làm, nhập lại được', () => {
    const list = { ...stepList(done), plan: { id: 'p1', doneCount: 1 } } as DiaryStepList;
    const v = overlaySteps(list, [undo('sent')], ME, NO_NAMES);
    expect(v.steps[0]).toMatchObject({ status: 'pending', waiting: { locked: false } });
    expect(v.steps[0]).not.toHaveProperty('doneOn');
    expect(v.plan.doneCount).toBe(0);
    const again = overlaySteps(list, [undo('sent'), confirm('s1')], ME, NO_NAMES);
    expect(again.steps[0]).toMatchObject({ status: 'confirmed', doneOn: '2026-12-20' });
    expect(again.plan.doneCount).toBe(1);
  });

  it('bỏ xác nhận đang chờ gửi: bước vẫn là đã làm, khóa tới khi gửi xong', () => {
    const v = overlaySteps(stepList(done), [undo()], ME, NO_NAMES);
    expect(v.steps[0]).toMatchObject({ status: 'confirmed', waiting: { locked: true } });
  });

  it('tên vật tư lấy từ danh mục đã lưu', () => {
    const edit = op('PUT', '/v1/diary/steps/s1', {
      ...work,
      doneOn: '2026-12-21',
      materials: [{ materialId: 'm1', quantity: '5' }],
    });
    const names = { materials: [{ id: 'm1', name: 'Phân Urê', unit: 'kg' }], machines: [] };
    const v = overlaySteps(stepList(step('s1', { status: 'confirmed' })), [edit], ME, names);
    expect(v.steps[0]).toMatchObject({
      doneOn: '2026-12-21',
      materials: [{ materialName: 'Phân Urê', unit: 'kg' }],
      waiting: { locked: false },
    });
  });
});

describe('sản lượng đang chờ gửi', () => {
  const overview = {
    plan: { id: 'p1', yieldUnit: 'ton' },
    items: [
      {
        id: 'h1',
        updatedAt: 'T',
        planId: 'p1',
        harvestedOn: '2026-12-10',
        createdAt: '2026-12-10',
        quantity: '2',
        areaHa: '0.5',
        machines: [],
      },
    ],
    harvestedHa: '0.5',
    totalQuantity: '2',
  } as unknown as HarvestOverview;
  const input = {
    planId: 'p1',
    harvestedOn: '2026-12-20',
    quantity: '3.25',
    areaHa: '1',
    machines: [],
  };

  it('đợt mới hiện đầu danh sách và cộng vào tổng; đợt bị từ chối hiện nhưng không cộng', () => {
    const v = overlayHarvest(
      overview,
      [
        op('POST', '/v1/harvests', { ...input, id: 'h2' }),
        op('POST', '/v1/harvests', { ...input, id: 'h3' }, 'failed'),
      ],
      ME,
    );
    expect(v.items).toHaveLength(3);
    expect(v.items[2]?.id).toBe('h1');
    expect(Number(v.totalQuantity)).toBe(5.25);
    expect(Number(v.harvestedHa)).toBe(1.5);
  });

  it('sửa đợt đã có: tổng đổi theo phần chênh; máy chủ đã có đợt thì không thêm lần hai', () => {
    const v = overlayHarvest(
      overview,
      [
        op('PUT', '/v1/harvests/h1', { ...input, quantity: '2.5', areaHa: '0.5' }),
        op('POST', '/v1/harvests', { ...input, id: 'h1' }, 'sent'),
      ],
      ME,
    );
    expect(v.items).toHaveLength(1);
    expect(Number(v.totalQuantity)).toBe(2.5);
  });

  it('đang chờ kết thúc thu hoạch thì báo để ẩn nút', () => {
    const finish = op('POST', '/v1/harvests/plans/p1/finish', {});
    expect(overlayHarvest(overview, [finish], ME).finishing).toBe(true);
    expect(overlayHarvest(overview, [], ME).finishing).toBe(false);
  });

  it('đợt đã xóa trên máy chủ không hiện lại từ bản lưu cũ và không tính vào tổng', () => {
    const remove = (status: OpStatus) => op('POST', '/v1/harvests/h1/delete', {}, status);
    const v = overlayHarvest(overview, [remove('sent')], ME);
    expect(v.items).toEqual([]);
    expect([Number(v.totalQuantity), Number(v.harvestedHa)]).toEqual([0, 0]);
    const waiting = overlayHarvest(overview, [remove('pending')], ME);
    expect(waiting.items).toHaveLength(1);
    expect(Number(waiting.harvestedHa)).toBe(0);
    expect(overlayHarvest(overview, [remove('failed')], ME).items).toHaveLength(1);
  });

  it('kết thúc thu hoạch đã gửi: bản lưu cũ vẫn hiện là đã xong', () => {
    const finish = op('POST', '/v1/harvests/plans/p1/finish', {}, 'sent');
    expect(overlayHarvest(overview, [finish], ME)).toMatchObject({
      finished: true,
      finishing: false,
    });
  });
});

describe('phiếu thu gom đang chờ gửi', () => {
  const create = op('POST', '/v1/sales/collections', {
    id: 't2',
    planId: 'p1',
    staffId: 'n1',
    appointmentOn: '2026-12-21',
  });
  const stepOp = (id: string, no: number, status?: OpStatus) =>
    op('POST', `/v1/sales/collections/${id}/steps/${no}`, { doneOn: '2026-12-20' }, status);
  const members = [
    { planId: 'p1', staffId: 'n1', staffName: 'Lê Thị Hoa', areaHa: '2' },
  ] as unknown as CollectionMemberOption[];
  const ticket = {
    id: 't1',
    staffName: 'Trần B',
    status: 'waiting_weigh',
    steps: [
      { no: 1, done: true },
      { no: 2, done: false },
    ],
    doneCount: 1,
  } as unknown as CollectionTicket;
  const list = {
    items: [ticket],
    total: 1,
    counts: { all: 1, waitingWeigh: 1 },
  } as unknown as CollectionList;

  it('phiếu mới hiện trong danh sách, đúng tab và tìm kiếm không dấu', () => {
    const at = (q: string, tab: 'waiting_weigh' | 'done' | null) =>
      overlayCollections(list, [create], members, ME, { q, tab });
    expect(at('', null)).toMatchObject({ total: 2, counts: { all: 2, waitingWeigh: 2 } });
    expect(at('', null).items[0]).toMatchObject({ id: 't2', staffName: 'Lê Thị Hoa', code: '' });
    expect(at('hoa', 'waiting_weigh').items).toHaveLength(2);
    expect(at('khong co', null).items).toHaveLength(1);
    expect(at('', 'done').items).toHaveLength(1);
    const sent = { ...create, status: 'sent' as const };
    const done = overlayCollections(list, [sent], members, ME, { q: '', tab: 'done' });
    expect(done.counts.all).toBe(1);
  });

  it('mở được phiếu chỉ có trên máy, khóa tới khi gửi xong', () => {
    expect(localTicket('t2', [create], members, ME)).toMatchObject({
      staffName: 'Lê Thị Hoa',
      waiting: { locked: true },
    });
    expect(localTicket('t9', [create], members, ME)).toBeUndefined();
  });

  it('bước đang chờ hiện đã làm; bước bị từ chối thì chưa', () => {
    const done = overlayTicket(ticket, [stepOp('t1', 2)], ME);
    expect(done).toMatchObject({ doneCount: 2, waiting: { state: 'waiting', locked: false } });
    expect(done.steps[1]).toMatchObject({ done: true, doneByName: ME });
    const rejected = overlayTicket(ticket, [stepOp('t1', 2, 'failed')], ME);
    expect(rejected.doneCount).toBe(1);
    expect(rejected.steps[1]).toMatchObject({ done: false, waiting: { state: 'failed' } });
  });
});

describe('cân mẫu đang chờ gửi', () => {
  const batch = {
    id: 'b1',
    minKg: '10',
    maxKg: '20',
    minSamples: 3,
    suggestedRolls: [4, 8, 12],
    samples: [{ id: 'x1', rollNo: 4, weightKg: '15', tight: true, passed: true }],
    passedCount: 1,
  } as unknown as WeighBatch;
  const sample = (id: string, rollNo: number, weightKg: string, status?: OpStatus) =>
    op(
      'POST',
      '/v1/sales/weigh-batches/b1/samples',
      { id, rollNo, weightKg, tight: true, photo: { id } },
      status,
    );

  it('cân nhiều cuộn liên tiếp: đếm cuộn đang chờ và không gợi ý lại', () => {
    const v = overlayWeigh(batch, [sample('x2', 8, '15'), sample('x3', 12, '25')]);
    expect(countedSamples(v)).toHaveLength(3);
    expect(v.passedCount).toBe(2);
    expect(nextRoll(v)).toBeNull();
  });

  it('cân lại cùng cuộn thì thay, không đếm thêm', () => {
    const v = overlayWeigh(batch, [sample('x2', 4, '30')]);
    expect(countedSamples(v)).toHaveLength(1);
    expect(v.passedCount).toBe(0);
  });

  it('đủ cuộn (kể cả đang chờ gửi) thì dừng cân; lô bị trả lại thì cân lại được một lần', () => {
    const draft = { ...batch, status: 'draft' } as WeighBatch;
    const two = [sample('x2', 8, '15'), sample('x3', 12, '15')];
    expect(enoughSamples(overlayWeigh(draft, two.slice(0, 1)))).toBe(false);
    expect(enoughSamples(overlayWeigh(draft, two))).toBe(true);

    const returned = {
      ...draft,
      reviewedAt: '2026-12-08T04:00:00Z',
      samples: [4, 8, 12].map((rollNo) => ({ ...draft.samples[0], id: `r${rollNo}`, rollNo })),
    } as WeighBatch;
    expect(enoughSamples(overlayWeigh(returned, []))).toBe(false);
    expect(enoughSamples(overlayWeigh(returned, [sample('x4', 8, '16', 'failed')]))).toBe(false);
    expect(enoughSamples(overlayWeigh(returned, [sample('x4', 8, '16')]))).toBe(true);
  });

  it('cuộn bị từ chối vẫn hiện, không tính, được gợi ý lại', () => {
    const v = overlayWeigh(batch, [sample('x2', 8, '15', 'failed')]);
    expect(v.samples).toHaveLength(2);
    expect(countedSamples(v)).toHaveLength(1);
    expect(nextRoll({ ...v, samples: countedSamples(v) })).toBe(8);
  });
});

describe('giữ mục phụ thuộc và bỏ mục đã gửi', () => {
  // Lỗi đã sửa: ảnh bị từ chối giữ xác nhận bước mãi, kể cả khi bước không bắt buộc ảnh hay máy chủ đã có ảnh khác của
  // bước (mục đã gửi bị xóa khỏi hàng đợi). Nay để máy chủ quyết; thiếu ảnh bắt buộc thì máy chủ báo lỗi tại bước.
  it('ảnh bị từ chối không giữ xác nhận bước; ảnh còn bị giữ thì xác nhận chờ ảnh', () => {
    expect(heldIds([photo('s1', 'failed'), confirm('s1')]).size).toBe(0);

    expect(heldIds([photo('s1', 'failed'), photo('s1'), confirm('s1')]).size).toBe(0);

    // Ảnh bị giữ vì ảnh trước cùng id bị từ chối (gửi lại bản khác): xác nhận bước chờ ảnh.
    const first = op('POST', '/v1/diary/steps/s0/photos', { id: 'a7' }, 'failed');
    const pic = op('POST', '/v1/diary/steps/s1/photos', { id: 'b7', replaces: 'a7' });
    const c = confirm('s1');
    expect([...heldIds([first, pic, c])]).toEqual([pic.id, c.id]);
    expect([...heldIds([first, pic, confirm('s2')])]).toEqual([pic.id]);
  });

  it('đợt thu bị từ chối thì giữ kết thúc thu hoạch của kế hoạch đó', () => {
    const h = op('POST', '/v1/harvests', { id: 'h9', planId: 'p1' }, 'failed');
    const same = op('POST', '/v1/harvests/plans/p1/finish', {});
    const other = op('POST', '/v1/harvests/plans/p2/finish', {});
    expect([...heldIds([h, same, other])]).toEqual([same.id]);
  });

  it('chỉ bản đọc có bản ghi đó mới thay được mục đã gửi', () => {
    const c = confirm('s1', 'sent');
    expect(covers(['diary', 'steps', 'p1'], stepList(step('s1')), c)).toBe(true);
    expect(covers(['diary', 'steps', 'p2'], stepList(step('s9')), c)).toBe(false);
    expect(covers(['home'], {}, c)).toBe(false);
    const t = op('POST', '/v1/sales/collections', { id: 't2' }, 'sent');
    expect(covers(['sales', 'collections', '', null], {}, t)).toBe(true);
    expect(covers(['sales', 'collections', 'hoa', null], {}, t)).toBe(false);
  });

  it('bước của phiếu ngoài trang đầu danh sách: danh sách không có phiếu đó thì chưa bỏ', () => {
    const s = op('POST', '/v1/sales/collections/t9/steps/2', { doneOn: '2026-12-20' }, 'sent');
    const key = ['sales', 'collections', '', null];
    expect(covers(key, { items: [{ id: 't1' }] }, s)).toBe(false);
    expect(covers(key, { items: [{ id: 't9' }] }, s)).toBe(true);
    expect(covers(['sales', 'collection', 't9'], {}, s)).toBe(true);
  });

  it('bỏ xác nhận, kết thúc thu hoạch: bản đọc mới của đúng bản ghi thì bỏ mục', () => {
    const undo = op('POST', '/v1/diary/steps/s1/unconfirm', {}, 'sent');
    expect(covers(['diary', 'step', 's1'], {}, undo)).toBe(true);
    const finish = op('POST', '/v1/harvests/plans/p1/finish', {}, 'sent');
    expect(covers(['harvest', 'plan', 'p1'], { items: [] }, finish)).toBe(true);
    expect(covers(['harvest', 'plan', 'p2'], { items: [] }, finish)).toBe(false);
  });

  it('giữ mọi mục làm đổi dữ liệu đang hiện, kể cả xóa; ảnh cân mẫu tìm được theo id', () => {
    expect(keptAfterSend(confirm('s1'))).toBe(true);
    expect(keptAfterSend(op('POST', '/v1/harvests/h1/delete', {}))).toBe(true);
    expect(keptAfterSend(op('PUT', '/v1/staff/n1', {}))).toBe(false);
    expect(photoIdOf(op('POST', '/v1/x/samples', { id: 'x', photo: { id: 'x' } }))).toBe('x');
  });
});
