import { describe, expect, it } from 'vitest';
import type {
  CollectionList,
  CollectionTicket,
  ContractList,
  DiaryStepDetail,
  DiaryStepList,
} from '@htx/api-client';
import {
  filterCollections,
  filterContracts,
  photoTotal,
  stepDetailFrom,
  ticketFrom,
} from './offlineLists';

const T1 = '2026-12-23T01:00:00.000Z';
const T2 = '2026-12-23T02:00:00.000Z';

const steps = (id: string, updatedAt: string) =>
  ({ plan: { id: 'p1' }, steps: [{ id, updatedAt }] }) as unknown as DiaryStepList;
const detail = (updatedAt: string) =>
  ({
    plan: { id: 'p1' },
    step: { id: 's1', updatedAt },
    photos: [{ id: 'f1' }],
  }) as unknown as DiaryStepDetail;

describe('stepDetailFrom', () => {
  it('chưa từng mở chi tiết: dựng từ danh sách bước, chưa có ảnh', () => {
    const d = stepDetailFrom(undefined, [{ data: steps('s1', 'a'), savedAt: T1 }], 's1');
    expect(d).toMatchObject({ plan: { id: 'p1' }, step: { id: 's1', updatedAt: 'a' }, photos: [] });
  });

  it('danh sách mới hơn bản chi tiết: lấy mốc sửa mới, giữ ảnh đã biết', () => {
    const d = stepDetailFrom(
      { data: detail('cũ'), savedAt: T1 },
      [{ data: steps('s1', 'mới'), savedAt: T2 }],
      's1',
    );
    expect(d?.step.updatedAt).toBe('mới');
    expect(d?.photos).toHaveLength(1);
  });

  it('bản chi tiết mới hơn: giữ bản chi tiết', () => {
    const own = detail('mới');
    expect(
      stepDetailFrom({ data: own, savedAt: T2 }, [{ data: steps('s1', 'cũ'), savedAt: T1 }], 's1'),
    ).toBe(own);
  });

  it('không có ở đâu: undefined', () => {
    expect(
      stepDetailFrom(undefined, [{ data: steps('s2', 'a'), savedAt: T1 }], 's1'),
    ).toBeUndefined();
  });
});

const ticket = (id: string, staffName: string, status: string) =>
  ({ id, code: `CT-TG-2026-${id}`, staffName, status }) as unknown as CollectionTicket;
const tickets = (...items: CollectionTicket[]): CollectionList => ({
  items,
  total: 9,
  page: 1,
  pageSize: 100,
  counts: { all: 9, waitingWeigh: 5, waitingReview: 1, done: 3 },
});

describe('ticketFrom', () => {
  it('lấy phiếu từ danh sách mới nhất có phiếu đó', () => {
    const t = ticketFrom(
      undefined,
      [
        { data: tickets(ticket('1', 'A', 'waiting_weigh')), savedAt: T1 },
        { data: tickets(ticket('1', 'A', 'done')), savedAt: T2 },
      ],
      '1',
    );
    expect(t?.status).toBe('done');
    expect(ticketFrom(undefined, [], '1')).toBeUndefined();
  });
});

describe('lọc danh sách đã lưu', () => {
  const all = tickets(
    ticket('1', 'Lê Thị Hoa', 'waiting_weigh'),
    ticket('2', 'Nguyễn Đức', 'done'),
    ticket('3', 'Trần Hoà', 'ended'),
  );

  it('tab Đã xong gồm cả phiếu Kết thúc; không tìm kiếm thì giữ số đếm của máy chủ', () => {
    const r = filterCollections(all, '', 'done');
    expect(r.items.map((t) => t.id)).toEqual(['2', '3']);
    expect(r.counts).toEqual(all.counts);
  });

  it('tìm theo tên không cần dấu, theo mã phiếu; đếm lại theo kết quả', () => {
    expect(filterCollections(all, 'hoa', null).items.map((t) => t.id)).toEqual(['1', '3']);
    expect(filterCollections(all, 'duc', null).items.map((t) => t.id)).toEqual(['2']);
    expect(filterCollections(all, '2026-2', null).items.map((t) => t.id)).toEqual(['2']);
    expect(filterCollections(all, 'hoa', 'waiting_weigh').counts).toEqual({
      all: 2,
      waitingWeigh: 1,
      waitingReview: 0,
      done: 1,
    });
  });

  it('hợp đồng: lọc theo tab và tên bên mua', () => {
    const list = {
      items: [
        { id: '1', code: 'HD1', buyerName: 'Công ty Rơm Vàng', status: 'pending' },
        { id: '2', code: 'HD2', buyerName: 'Trại nấm', status: 'signed' },
      ],
      total: 2,
      page: 1,
      pageSize: 100,
      counts: { all: 2, pending: 1, signed: 1, completed: 0 },
    } as unknown as ContractList;
    expect(filterContracts(list, '', 'signed').items.map((c) => c.id)).toEqual(['2']);
    expect(filterContracts(list, 'rom vang', null).counts).toMatchObject({ all: 1, pending: 1 });
  });
});

describe('photoTotal', () => {
  it('có danh sách ảnh: ảnh đang chờ đã khai báo không bị đếm hai lần', () => {
    expect(photoTotal({ listed: 3, shown: 2, waiting: 1, undeclared: 1, counted: 3 })).toBe(3);
    expect(photoTotal({ listed: 2, shown: 2, waiting: 1, undeclared: 1, counted: 2 })).toBe(3);
  });

  it('mất mạng chưa có danh sách ảnh: cộng số máy chủ đã đếm', () => {
    expect(photoTotal({ listed: 0, shown: 0, waiting: 1, undeclared: 1, counted: 4 })).toBe(5);
    expect(photoTotal({ listed: 0, shown: 0, waiting: 2, undeclared: 0, counted: 2 })).toBe(2);
    expect(photoTotal({ listed: 0, shown: 0, waiting: 2, undeclared: 2, counted: 0 })).toBe(2);
  });
});
