import { vi } from '@htx/shared';
import { describe, expect, it } from 'vitest';
import { doneOnError, workErrors, workOf, type WorkValue } from './work';

const plan = { kind: 'crop', areaHa: '2.5' } as const;
const ok: WorkValue = {
  areaHa: '2,5',
  materials: [{ materialId: 'm1', qty: '10' }],
  machines: [{ machineTypeId: 'k1', machineCount: 1, source: 'own', workload: '1.5' }],
  deviation: false,
  note: '',
};
const err = vi.diary.err;

describe('kiểm nội dung việc trước khi lưu, kể cả lúc mất mạng', () => {
  it('nội dung đúng thì không có lỗi', () => {
    expect(workErrors(ok, plan)).toEqual({});
  });

  it('diện tích trống, bằng 0, vượt kế hoạch', () => {
    expect(workErrors({ ...ok, areaHa: '' }, plan)).toEqual({ areaHa: err.area });
    expect(workErrors({ ...ok, areaHa: '0' }, plan)).toEqual({ areaHa: err.area });
    expect(workErrors({ ...ok, areaHa: '2.51' }, plan)).toEqual({ areaHa: err.areaOver('2,5') });
  });

  it('kế hoạch vật nuôi không kiểm diện tích', () => {
    expect(workErrors({ ...ok, areaHa: '' }, { ...plan, kind: 'livestock' })).toEqual({});
  });

  it('làm khác quy trình phải có ghi chú', () => {
    expect(workErrors({ ...ok, deviation: true, note: ' ' }, plan)).toEqual({ note: err.note });
  });

  it('vật tư chưa chọn, trùng, thiếu số lượng: báo đúng dòng', () => {
    const materials = [
      { materialId: 'm1', qty: '1' },
      { materialId: 'm1', qty: '2' },
      { materialId: 'm2', qty: '0' },
      { materialId: '', qty: '' },
    ];
    expect(workErrors({ ...ok, materials }, plan)).toEqual({
      'materials[1].materialId': err.materialTwice,
      'materials[2].qty': err.qty,
      'materials[3].materialId': vi.diary.pickMaterial,
    });
  });

  it('máy chưa chọn, số máy 0, thiếu khối lượng', () => {
    const machines = [{ machineTypeId: '', machineCount: 0, source: 'own' as const, workload: '' }];
    expect(workErrors({ ...ok, machines }, plan)).toEqual({
      'machines[0].machineTypeId': vi.diary.pickMachine,
      'machines[0].machineCount': err.machineCount,
      'machines[0].workload': err.workload,
    });
  });

  it('ngày làm sau hôm nay', () => {
    expect(doneOnError('2026-12-28', '2026-12-28')).toBeNull();
    expect(doneOnError('2026-12-29', '2026-12-28')).toBe(err.future);
  });

  it('mở lại nội dung đã nhập, ghi chú trống thì để chuỗi rỗng', () => {
    const { note: _note, ...body } = ok;
    expect(workOf(body)).toEqual(ok);
  });
});
