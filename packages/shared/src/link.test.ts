import { describe, expect, it } from 'vitest';
import { vi as text } from './i18n/vi.js';
import { type LinkType, linkRefusedTypes, linkShownTypes, planLinkDecision } from './link.js';

const four: LinkType[] = ['plan_calendar', 'diary', 'yield', 'material_price'];
const two: LinkType[] = ['plan_calendar', 'yield'];

describe('planLinkDecision', () => {
  it('cho xem 2 trong 4 loại là đồng ý 2 loại, không từ chối cả yêu cầu', () => {
    expect(planLinkDecision(four, two)).toEqual({
      decision: 'approve',
      allowed: two,
      refused: ['diary', 'material_price'],
    });
  });

  it('cho xem hết thì không có loại bị từ chối', () => {
    expect(planLinkDecision(four, four)).toEqual({
      decision: 'approve',
      allowed: four,
      refused: [],
    });
  });

  it('không cho loại nào mới là từ chối cả yêu cầu', () => {
    expect(planLinkDecision(four, [])).toEqual({ decision: 'reject', allowed: [], refused: four });
  });

  it('bỏ loại ngoài danh sách được chọn (HTX kia đã không chia sẻ)', () => {
    expect(planLinkDecision(two, four).allowed).toEqual(two);
  });
});

describe('loại dữ liệu hiển thị', () => {
  it.each(['pending_admin', 'active', 'merged', 'expired', 'revoked'])(
    '%s: hiện loại được đồng ý và loại không được cho xem',
    (status) => {
      const l = { status, requestedTypes: four, dataTypes: two, rejectedByAdmin: false };
      expect(linkShownTypes(l)).toEqual(two);
      expect(linkRefusedTypes(l)).toEqual(['diary', 'material_price']);
    },
  );

  it('Admin từ chối sau khi HTX kia đồng ý một phần: vẫn hiện đúng phần HTX kia đã đồng ý', () => {
    const l = { status: 'rejected', requestedTypes: four, dataTypes: two, rejectedByAdmin: true };
    expect(linkShownTypes(l)).toEqual(two);
    expect(linkRefusedTypes(l)).toEqual(['diary', 'material_price']);
  });

  it.each(['pending_owner', 'rejected'])('%s: hiện loại đã xin', (status) => {
    const l = { status, requestedTypes: four, dataTypes: four, rejectedByAdmin: false };
    expect(linkShownTypes(l)).toEqual(four);
    expect(linkRefusedTypes(l)).toEqual([]);
  });
});

describe('chữ trên nút duyệt', () => {
  it('nói rõ số loại đồng ý và từ chối', () => {
    expect(text.link.decideButton(4, 0)).toBe('Đồng ý cả 4 loại');
    expect(text.link.decideButton(1, 0)).toBe('Đồng ý chia sẻ');
    expect(text.link.decideButton(2, 2)).toBe('Đồng ý 2 loại, từ chối 2 loại');
    expect(text.link.decideButton(0, 4)).toBe('Từ chối cả yêu cầu');
  });
});
