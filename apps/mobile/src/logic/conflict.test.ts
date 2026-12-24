import { describe, expect, it } from 'vitest';
import { ApiClientError } from '@htx/api-client';
import { vi as text } from '@htx/shared';
import { editedByOther, editedByOtherText, writeErrorText } from './conflict';

const conflict = (details: unknown) =>
  new ApiClientError(409, 'EDITED_BY_OTHER', 'Bản ghi đã được người khác sửa', details);

describe('xung đột chỉnh sửa (BRD làm việc khi mất mạng)', () => {
  it('đọc chi tiết EDITED_BY_OTHER', () => {
    const info = editedByOther(
      conflict({
        entity: 'harvest_batch',
        entityId: 'b1',
        updatedAt: '2026-12-08T04:00:00Z',
        updatedByName: 'Quản lý A',
        deleted: false,
      }),
    );
    expect(info).toEqual({
      entity: 'harvest_batch',
      entityId: 'b1',
      updatedAt: '2026-12-08T04:00:00Z',
      updatedByName: 'Quản lý A',
      deleted: false,
    });
  });

  it('lỗi khác hoặc chi tiết hỏng thì không phải xung đột', () => {
    expect(editedByOther(new ApiClientError(409, 'CONFLICT', 'x'))).toBeNull();
    expect(editedByOther(conflict(undefined))).toBeNull();
    expect(editedByOther(new TypeError('Network request failed'))).toBeNull();
  });

  it('câu báo nêu ai sửa, lúc nào theo giờ Việt Nam', () => {
    const info = {
      entity: 'diary_step' as const,
      entityId: 's1',
      updatedAt: '2026-12-08T04:00:00Z',
      updatedByName: 'Quản lý A',
      deleted: false,
    };
    expect(editedByOtherText(info)).toBe(text.conflict.edited('Quản lý A', '11:00 08/12/2026'));
    expect(editedByOtherText({ ...info, deleted: true, updatedByName: undefined })).toBe(
      text.conflict.deleted(text.conflict.someone, '11:00 08/12/2026'),
    );
  });

  it('người khác xác nhận bước, cân cuộn: câu báo nêu số bước, số cuộn', () => {
    const base = { entityId: 'x', updatedAt: '2026-12-08T04:00:00Z', updatedByName: 'Cán bộ B' };
    const at = '11:00 08/12/2026';
    for (const entity of ['diary_step', 'collection_step'])
      expect(writeErrorText(conflict({ ...base, entity, stepNo: 6 }))).toBe(
        text.conflict.confirmedStep('Cán bộ B', 6, at),
      );
    expect(writeErrorText(conflict({ ...base, entity: 'weigh_sample', rollNo: 12 }))).toBe(
      text.conflict.weighedRoll('Cán bộ B', 12, at),
    );
  });

  it('writeErrorText: xung đột ra câu riêng, lỗi khác giữ câu máy chủ', () => {
    const err = conflict({
      entity: 'diary_step',
      entityId: 's1',
      updatedAt: '2026-12-08T04:00:00Z',
      deleted: false,
    });
    expect(writeErrorText(err)).toBe(
      text.conflict.edited(text.conflict.someone, '11:00 08/12/2026'),
    );
    expect(
      writeErrorText(new ApiClientError(422, 'VALIDATION_FAILED', 'Dữ liệu chưa hợp lệ')),
    ).toBe('Dữ liệu chưa hợp lệ');
  });

  it('writeErrorText: dữ liệu sai thì kèm câu của ô sai đầu tiên', () => {
    const err = new ApiClientError(400, 'VALIDATION_FAILED', 'Dữ liệu chưa hợp lệ', [
      { path: 'baseUpdatedAt', message: 'Thiếu mốc sửa của bản đã tải về, vui lòng cập nhật app' },
      { path: 'areaHa', message: 'Nhập diện tích' },
    ]);
    expect(writeErrorText(err)).toBe(
      'Dữ liệu chưa hợp lệ: Thiếu mốc sửa của bản đã tải về, vui lòng cập nhật app',
    );
    expect(
      writeErrorText(new ApiClientError(400, 'VALIDATION_FAILED', 'Dữ liệu chưa hợp lệ', [])),
    ).toBe('Dữ liệu chưa hợp lệ');
  });

  it('loại bản ghi app chưa biết thì không đoán nhãn, coi như lỗi thường', () => {
    const err = conflict({ entity: 'contract', entityId: 'c1', updatedAt: '2026-12-08T04:00:00Z' });
    expect(editedByOther(err)).toBeNull();
    expect(writeErrorText(err)).toBe('Bản ghi đã được người khác sửa');
  });

  it('writeErrorText: mất mạng thì câu tiếng Việt, không hiện câu tiếng Anh của hệ thống', () => {
    expect(writeErrorText(new TypeError('Network request failed'))).toBe(text.form.offline);
  });
});
