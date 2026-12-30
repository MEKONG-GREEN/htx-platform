import { ApiClientError, type Link, type LinkDataType, type TaskSummary } from '@htx/api-client';
import { formatVnd, vi as text } from '@htx/shared';
import { describe, expect, it } from 'vitest';
import {
  checkResult,
  checkTask,
  doneOn,
  dueText,
  nextSteps,
  progressOf,
  reworkError,
  taskBadge,
  taskErr,
  type TaskForm,
} from './task';
import {
  checkLink,
  formatValue,
  linkBadge,
  linkSub,
  linkTarget,
  linkTitle,
  linkViewType,
  rowLabel,
  toggleType,
  linkOptionsError,
} from './link';

const form = (p: Partial<TaskForm> = {}): TaskForm => ({
  title: 'Thăm đồng ấp 3',
  assigneeId: 'u1',
  dueOn: '2026-12-10',
  priority: 'normal',
  resultKind: 'photo',
  requirement: '',
  planId: null,
  stepId: null,
  progress: null,
  ...p,
});

const today = '2026-12-08';

describe('FN-25 giao việc', () => {
  it('form hợp lệ không có lỗi', () => {
    expect(checkTask(form(), today)).toEqual({});
  });

  it('GiaoViecLoi: chưa chọn người nhận và hạn đã qua (AC-02)', () => {
    const e = checkTask(form({ assigneeId: null, dueOn: '2026-12-07' }), today);
    expect(e.assigneeId).toBe('Chưa chọn người nhận việc');
    expect(e.dueOn).toBe('Hạn đã qua. Chọn từ hôm nay (08/12).');
  });

  it('hạn hôm nay hợp lệ; sửa việc giữ hạn cũ đã qua thì không chặn', () => {
    expect(checkTask(form({ dueOn: today }), today)).toEqual({});
    expect(checkTask(form({ dueOn: '2026-12-01' }), today, '2026-12-01')).toEqual({});
    expect(checkTask(form({ dueOn: '2026-12-02' }), today, '2026-12-01').dueOn).toBe(
      taskErr.duePast(today),
    );
  });

  it('tên việc, yêu cầu, bước quy trình', () => {
    expect(checkTask(form({ title: '  ' }), today).title).toBe(taskErr.title);
    expect(checkTask(form({ title: 'a'.repeat(201) }), today).title).toBe(taskErr.titleLong);
    expect(checkTask(form({ requirement: 'a'.repeat(501) }), today).requirement).toBe(
      taskErr.requirementLong,
    );
    expect(checkTask(form({ planId: 'p1' }), today).stepId).toBe(taskErr.step);
    expect(checkTask(form({ planId: 'p1', stepId: 'x' }), today)).toEqual({});
  });

  it('nhãn: quá hạn ưu tiên, Xong cho việc đã duyệt', () => {
    expect(taskBadge({ status: 'in_progress', overdue: true })).toEqual({
      text: 'Quá hạn',
      tone: 'danger',
    });
    expect(taskBadge({ status: 'approved', overdue: false }).text).toBe('Xong');
    expect(taskBadge({ status: 'new', overdue: false }).text).toBe('Mới giao');
  });

  it('chữ hạn trên dòng', () => {
    const t = { dueOn: '2026-12-02', status: 'in_progress' } as TaskSummary;
    expect(dueText(t, today)).toBe('hạn 02/12');
    expect(dueText({ ...t, dueOn: '2026-12-07' }, today)).toBe('hạn hôm qua');
    expect(dueText({ ...t, dueOn: today }, today)).toBe('hạn hôm nay');
    expect(dueText({ ...t, status: 'approved', doneOn: '2026-11-29' }, today)).toBe('xong 29/11');
  });

  it('tiến độ suy từ trạng thái (G7-04)', () => {
    expect(progressOf('new')).toBe('new');
    expect(progressOf('received')).toBe('in_progress');
    expect(progressOf('submitted')).toBe('in_progress');
    expect(progressOf('approved')).toBe('done');
  });

  it('ngày xong theo giờ Việt Nam', () => {
    expect(
      doneOn({
        events: [
          { kind: 'assigned', at: '2026-11-28T01:00:00Z', byName: 'A' },
          { kind: 'approved', at: '2026-11-29T18:00:00Z', byName: 'A' },
        ],
      }),
    ).toBe('2026-11-30');
    expect(doneOn({ events: [] })).toBeNull();
  });

  it('BR-02 ảnh bắt buộc, G7-07 số liệu bắt buộc khi Ghi số liệu', () => {
    expect(checkResult('photo', 0, '').photos).toBeTruthy();
    expect(checkResult('photo', 1, '')).toEqual({});
    expect(checkResult('number', 0, ' ').value).toBe('Nhập số liệu kết quả');
    expect(checkResult('none', 0, '')).toEqual({});
  });

  it('G7-08 làm lại cần lý do; bước tiếp theo theo loại kết quả', () => {
    expect(reworkError(' ')).toBeTruthy();
    expect(reworkError('Ảnh mờ')).toBeNull();
    expect(nextSteps({ recipientName: 'Anh Tâm', resultKind: 'photo' })).toEqual([
      'Anh Tâm nhận thông báo trong app',
      text.task.nextRemind,
      text.task.nextPhoto,
    ]);
  });
});

describe('FN-26 liên kết HTX', () => {
  const htxA = { id: 'a', name: 'HTX Tân Phú', provinceName: 'Vĩnh Long' };
  const htxB = { id: 'b', name: 'HTX Long Thạnh', provinceName: 'Cần Thơ' };
  const base: Link = {
    id: 'l1',
    viewer: htxA,
    owner: htxB,
    outgoing: true,
    dataTypes: [],
    requestedTypes: ['plan_calendar', 'material_price'],
    months: 6,
    reason: null,
    status: 'pending_owner',
    byAdmin: false,
    parentId: null,
    requestedAt: '2026-11-29T18:30:00Z',
    requestedByName: 'Chị Lan',
    ownerDecidedAt: null,
    adminDecidedAt: null,
    rejectReason: null,
    rejectedByAdmin: false,
    startsOn: null,
    endsOn: null,
    revokedAt: null,
    pendingExtra: null,
    actions: { decide: false, view: false, requestMore: false },
  };

  it('LienKetLoi: chưa chọn HTX, dữ liệu, thời hạn', () => {
    expect(checkLink({ ownerHtxId: null, dataTypes: [], months: null, reason: '' })).toEqual({
      ownerHtxId: text.link.err.htx,
      dataTypes: 'Chọn ít nhất một loại dữ liệu',
      months: text.link.err.months,
    });
    expect(checkLink({ ownerHtxId: 'b', dataTypes: ['diary'], months: 3, reason: '' })).toEqual({});
  });

  it('chọn loại giữ thứ tự danh mục', () => {
    const all = ['plan_calendar', 'diary', 'yield'] as const;
    expect(toggleType(all, ['yield'], 'plan_calendar')).toEqual(['plan_calendar', 'yield']);
    expect(toggleType(all, ['yield', 'diary'], 'yield')).toEqual(['diary']);
  });

  it('dòng danh sách theo chiều và trạng thái (artboard DSLienKet)', () => {
    const incoming = { ...base, outgoing: false };
    expect(linkTitle(incoming)).toBe('HTX Tân Phú xin xem dữ liệu');
    expect(linkSub(incoming)).toBe('Lịch vụ, giá vật tư · gửi 30/11');
    expect(linkBadge(incoming)).toEqual({ text: 'Chờ duyệt', tone: 'danger' });
    const active = {
      ...base,
      status: 'active' as const,
      dataTypes: ['plan_calendar', 'yield'] as LinkDataType[],
      endsOn: '2027-12-31',
    };
    expect(linkSub({ ...active, outgoing: false })).toBe(
      'Chia sẻ lịch vụ, sản lượng · đến 12/2027',
    );
    expect(linkSub(active)).toBe('Bạn xem lịch vụ, sản lượng · đến 12/2027');
    expect(linkTitle(active)).toBe('HTX Long Thạnh');
    // HTX kia chỉ đồng ý một trong hai loại: danh sách hiện loại được đồng ý.
    expect(linkSub({ ...base, status: 'pending_admin', dataTypes: ['plan_calendar'] })).toBe(
      'Bạn xin lịch vụ · HTX Long Thạnh đã đồng ý',
    );
    expect(linkBadge({ status: 'pending_admin', outgoing: true }).text).toBe('Chờ Admin duyệt');
  });

  it('bấm dòng: được xem thì sang XemLienKet', () => {
    expect(linkTarget({ actions: { decide: false, view: true, requestMore: true } })).toBe(
      '/XemLienKet',
    );
    expect(linkTarget({ actions: { decide: true, view: false, requestMore: false } })).toBe(
      '/DuyetLienKet',
    );
  });

  it('hiện số liệu theo kiểu (G7-12)', () => {
    expect(formatValue('2026-11-18', 'date')).toBe('18/11/2026');
    expect(formatValue('142.5', 'area')).toBe('142,5 ha');
    expect(formatValue('71', 'percent')).toBe('71%');
    expect(formatValue('5/9', 'ratio')).toBe('5/9');
    expect(formatValue(null, 'text')).toBe('—');
    expect(formatValue('22', 'quantity', 'ton')).toBe('22 tấn');
    expect(formatValue('12.5', 'quantity', 'kg')).toBe('12,5 kg');
    expect(formatValue('300', 'quantity', 'fruit')).toBe('300 trái');
    expect(formatValue('40', 'quantity', 'bunch')).toBe('40 bó');
    // Đơn vị ngoài danh mục (máy chủ mới hơn app) hiện nguyên văn, không lỗi màn hình.
    expect(formatValue('5', 'quantity', 'thùng')).toBe('5 thùng');
    expect(formatValue('350000', 'money', 'bao')).toBe(`${formatVnd(350000n)}/bao`);
    expect(rowLabel({ metric: 'expected_yield', label: 'Lúa' })).toBe('Lúa · dự kiến');
    expect(rowLabel({ metric: 'rice_area', label: null })).toBe('Diện tích lúa');
  });
});

describe('linkOptionsError (TaoLienKet: không lấy được danh sách HTX)', () => {
  it('HTX chưa đồng ý điều khoản: báo lý do và mở màn điều khoản', () => {
    const err = new ApiClientError(
      403,
      'TERMS_NOT_ACCEPTED',
      'HTX chưa đồng ý điều khoản nên chưa vào được các chức năng nhập liệu',
    );
    expect(linkOptionsError(err)).toEqual({
      text: 'HTX chưa đồng ý điều khoản nên chưa vào được các chức năng nhập liệu',
      action: 'terms',
    });
  });

  it('lỗi khác (không có quyền, mất mạng): báo lý do và cho thử lại', () => {
    expect(linkOptionsError(new ApiClientError(403, 'FORBIDDEN', 'Không có quyền'))).toEqual({
      text: 'Không có quyền',
      action: 'retry',
    });
    expect(linkOptionsError(new TypeError('Network request failed'))).toEqual({
      text: text.form.offline,
      action: 'retry',
    });
  });
});

describe('linkViewType (tab trên XemLienKet)', () => {
  it('chưa chọn thì mở loại đầu tiên được xem', () => {
    expect(linkViewType(['diary', 'yield'], null)).toBe('diary');
  });

  it('giữ loại đang chọn khi còn được phép', () => {
    expect(linkViewType(['diary', 'yield'], 'yield')).toBe('yield');
  });

  it('loại đang chọn bị từ chối trong danh sách mới: chuyển sang loại được xem', () => {
    expect(linkViewType(['yield'], 'plan_calendar')).toBe('yield');
  });

  it('không còn loại nào thì không xem gì', () => {
    expect(linkViewType([], 'yield')).toBeNull();
  });
});
