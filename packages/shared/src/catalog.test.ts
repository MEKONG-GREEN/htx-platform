import { describe, expect, it } from 'vitest';

import {
  ENUMS,
  isLivestockOnlyMaterialGroup,
  isMaterialGroupAllowed,
  materialGroupsFor,
} from './catalog.js';

describe('nhóm vật tư theo lĩnh vực', () => {
  it('cây trồng dùng mọi nhóm trừ Thức ăn, Vắc-xin/Thuốc', () => {
    for (const g of ENUMS.materialGroup) {
      expect(isMaterialGroupAllowed('crop', g)).toBe(g !== 'feed' && g !== 'vet_medicine');
    }
  });

  it('vật nuôi chỉ dùng Thức ăn, Vắc-xin/Thuốc, Nhiên liệu', () => {
    expect([...materialGroupsFor('livestock')].sort()).toEqual(['feed', 'fuel', 'vet_medicine']);
    expect(isMaterialGroupAllowed('livestock', 'fertilizer')).toBe(false);
    expect(isMaterialGroupAllowed('livestock', 'collection')).toBe(false);
  });

  it('mọi nhóm thuộc ít nhất một lĩnh vực', () => {
    for (const g of ENUMS.materialGroup) {
      expect(isMaterialGroupAllowed('crop', g) || isMaterialGroupAllowed('livestock', g)).toBe(
        true,
      );
    }
  });

  it('nhận biết nhóm chỉ dùng cho vật nuôi', () => {
    expect(isLivestockOnlyMaterialGroup('feed')).toBe(true);
    expect(isLivestockOnlyMaterialGroup('vet_medicine')).toBe(true);
    expect(isLivestockOnlyMaterialGroup('fuel')).toBe(false);
  });
});
