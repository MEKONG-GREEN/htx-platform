import type { TaskSummary } from '@htx/api-client';
import { vi as text } from '@htx/shared';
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

const form = (p: Partial<TaskForm> = {}): TaskForm => ({
  title: 'Thăm đồng ấp 3',
  staffId: 's1',
  teamId: null,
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
    const e = checkTask(form({ staffId: null, dueOn: '2026-12-07' }), today);
    expect(e.staffId).toBe('Chưa chọn người nhận việc');
    expect(e.dueOn).toBe('Hạn đã qua. Chọn từ hôm nay (08/12).');
  });

  it('hạn hôm nay hợp lệ; sửa việc giữ hạn cũ đã qua thì không chặn', () => {
    expect(checkTask(form({ dueOn: today }), today)).toEqual({});
    expect(checkTask(form({ dueOn: '2026-12-01' }), today, '2026-12-01')).toEqual({});
    expect(checkTask(form({ dueOn: '2026-12-02' }), today, '2026-12-01').dueOn).toBe(
      taskErr.duePast(today),
    );
  });

  it('giao cho tổ là đủ người nhận; tên việc, yêu cầu, bước quy trình', () => {
    expect(checkTask(form({ staffId: null, teamId: 't1' }), today)).toEqual({});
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
