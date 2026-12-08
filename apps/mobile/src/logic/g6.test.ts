import type {
  CollectionParcelOption,
  CollectionTicket,
  ContractProductOption,
  StockItem,
} from '@htx/api-client';
import { vi as text } from '@htx/shared';
import { describe, expect, it } from 'vitest';
import {
  checkCollection,
  checkContract,
  checkReview,
  checkService,
  contractAmount,
  hasSignature,
  nextRoll,
  normPoint,
  percent,
  productKey,
  samplePassed,
  serviceAmount,
  serviceLocked,
  shortMoney,
  sparkline,
  stepState,
  stepWeight,
  validWeight,
  validWorkDays,
  type ServiceForm,
} from './sales';

const stock = [{ materialId: 'm1', qty: '28', unit: 'chai' }] as StockItem[];
const baseService: ServiceForm = {
  kind: 'plow',
  customName: '',
  staffId: 's1',
  teamId: null,
  workOn: '2026-12-03',
  machineTypeId: 'mt',
  machineSource: 'own',
  materialId: null,
  qty: '',
  workDays: '2',
  unitPrice: '1200000',
  payment: 'debt',
};

describe('FN-20 dịch vụ', () => {
  it('BR-01: tiền thuê máy = ngày công × giá; bán vật tư = số lượng × đơn giá, làm tròn tới đồng', () => {
    expect(serviceAmount('plow', '2', '1200000')).toBe(2_400_000n);
    expect(serviceAmount('plow', '1,5', '1.200.000')).toBe(1_800_000n);
    expect(serviceAmount('material', '0.333', '1000')).toBe(333n);
    expect(serviceAmount(null, '2', '1000')).toBe(0n);
  });

  it('ngày công lẻ tới 0,1', () => {
    expect(validWorkDays('1.5')).toBe(true);
    expect(validWorkDays('1.25')).toBe(false);
    expect(validWorkDays('0')).toBe(false);
  });

  it('form hợp lệ không có lỗi; thuê máy thiếu loại máy, nguồn máy thì báo', () => {
    expect(checkService(baseService, stock)).toEqual({});
    const e = checkService({ ...baseService, machineTypeId: null, machineSource: null }, stock);
    expect(e.machineTypeId).toBe(text.service.err.machineType);
    expect(e.machineSource).toBe(text.service.err.machineSource);
  });

  it('thiếu người nhận báo "Chưa chọn cán bộ HTX nhận dịch vụ"; tổ chỉ Đã thu (G6-03)', () => {
    expect(checkService({ ...baseService, staffId: null }, stock).staffId).toBe(
      text.service.err.recipient,
    );
    const team = checkService({ ...baseService, staffId: null, teamId: 't1' }, stock);
    expect(team.payment).toBe(text.service.err.teamPaid);
  });

  it('AC-02: bán vật tư vượt tồn bị chặn (G6-05)', () => {
    const f: ServiceForm = { ...baseService, kind: 'material', materialId: 'm1', qty: '30' };
    expect(checkService(f, stock).qty).toBe(text.service.err.stock('28', 'chai'));
    expect(checkService({ ...f, qty: '28' }, stock)).toEqual({});
  });

  it('tiền gọn và tỷ lệ', () => {
    expect(shortMoney('1800000')).toBe('1,8 tr');
    expect(shortMoney(96_480_000n, true)).toBe('96,5 triệu đ');
    expect(shortMoney('500000')).toBe('500.000 đ');
    expect(percent(9, 46)).toBe(20);
    expect(percent(0, 0)).toBe(0);
  });

  it('G6-23: phiếu Ghi nợ đã thu một phần thì khóa sửa', () => {
    expect(serviceLocked({ payment: 'debt', paid: '100', cancelled: false })).toBe(true);
    expect(serviceLocked({ payment: 'paid', paid: '2400000', cancelled: false })).toBe(false);
    expect(serviceLocked({ payment: 'debt', paid: '0', cancelled: true })).toBe(true);
  });
});

const rice = {
  planId: 'p1',
  product: 'main',
  unit: 'tấn',
  priceUnit: 'đ/kg',
  available: '228',
} as ContractProductOption;
const straw = {
  planId: 'p1',
  product: 'straw',
  unit: 'cuộn',
  priceUnit: 'đ/cuộn',
  available: '500',
} as ContractProductOption;

describe('FN-21 hợp đồng', () => {
  const f = {
    buyerName: 'Công ty Mẫu',
    buyerEmail: 'mua@example.test',
    product: productKey(rice),
    qty: '120',
    price: '7200',
    deliverFrom: '2027-03-01',
    deliverTo: '2027-03-15',
  };

  it('thành tiền: tấn × 1000 × đ/kg; rơm cuộn × đ/cuộn', () => {
    expect(contractAmount(rice, '120', '7200')).toBe(864_000_000n);
    expect(contractAmount(straw, '500', '25000')).toBe(12_500_000n);
  });

  it('AC-01: vượt số còn bán thì chặn với câu "Kế hoạch chỉ còn 228 tấn chưa có hợp đồng"', () => {
    expect(checkContract(f, [rice, straw])).toEqual({});
    expect(checkContract({ ...f, qty: '230' }, [rice]).qty).toBe(
      'Kế hoạch chỉ còn 228 tấn chưa có hợp đồng',
    );
  });

  it('rơm cuộn là số nguyên; thiếu email, email sai báo lỗi (G6-08)', () => {
    const s = { ...f, product: productKey(straw), qty: '10.5' };
    expect(checkContract(s, [straw]).qty).toBe(text.contract.err.rolls);
    expect(checkContract({ ...f, buyerEmail: '' }, [rice]).buyerEmail).toBe(
      text.contract.err.email,
    );
    expect(checkContract({ ...f, buyerEmail: 'abc' }, [rice]).buyerEmail).toBe(
      text.contract.err.emailFormat,
    );
    expect(checkContract({ ...f, buyerName: ' ' }, [rice]).buyerName).toBe(text.contract.err.buyer);
  });

  it('chữ ký: tọa độ chuẩn hóa 0..1, cần ít nhất một nét', () => {
    expect(normPoint(50, 25, 200, 100)).toEqual([0.25, 0.25]);
    expect(normPoint(-5, 300, 200, 100)).toEqual([0, 1]);
    expect(hasSignature([])).toBe(false);
    expect(hasSignature([[[0.1, 0.2]]])).toBe(true);
  });
});

describe('FN-23 thu gom rơm', () => {
  const parcel = {
    parcelId: 'pc',
    areaHa: '2',
    forecastRolls: 600,
  } as CollectionParcelOption;
  const ok = {
    parcelId: 'pc',
    expectedRolls: '600',
    appointmentOn: '2026-12-02',
    vehicle: 'htx' as const,
  };

  it('vượt dự báo của thửa thì báo lỗi theo thiết kế (BR-03)', () => {
    expect(checkCollection(ok, [parcel])).toEqual({});
    expect(checkCollection({ ...ok, expectedRolls: '601' }, [parcel]).expectedRolls).toBe(
      'Vượt dự báo của thửa (khoảng 600 cuộn với 2 ha). Kiểm tra lại.',
    );
    expect(checkCollection({ ...ok, appointmentOn: null }, [parcel]).appointmentOn).toBe(
      'Chọn ngày hẹn thu',
    );
  });

  it('AC-01: bước Nhập kho khóa khi Cân mẫu chưa Xong; Cân mẫu tự Xong theo lô', () => {
    const t = {
      status: 'waiting_weigh',
      steps: [1, 2, 3, 4].map((no) => ({ no, done: true })),
    } as unknown as CollectionTicket;
    expect(stepState(t, 5)).toBe('auto');
    expect(stepState(t, 6)).toBe('locked');
    const passed = { ...t, steps: [...t.steps, { no: 5, done: true }] } as CollectionTicket;
    expect(stepState(passed, 6)).toBe('open');
    expect(stepState({ ...t, status: 'ended' } as CollectionTicket, 6)).toBe('closed');
  });

  it('AC-02: cuộn 14,6 kg bó chặt với thông số 15–25 kg là Không chuẩn', () => {
    expect(samplePassed('14.6', '15', '25', true)).toBe(false);
    expect(samplePassed('15', '15', '25', true)).toBe(true);
    expect(samplePassed('19.8', '15', '25', false)).toBe(false);
    expect(samplePassed('25.1', '15', '25', true)).toBe(false);
  });

  it('khối lượng ± 0,1 kg và cuộn gợi ý tiếp theo', () => {
    expect(stepWeight('19.8', 1)).toBe('19.9');
    expect(stepWeight('0', -1)).toBe('0');
    expect(validWeight('19.85')).toBe(false);
    expect(nextRoll({ suggestedRolls: [347, 12, 90], samples: [{ rollNo: 347 }] } as never)).toBe(
      12,
    );
  });

  it('AC-03: có cuộn không chuẩn mà thiếu ý kiến thì không duyệt được', () => {
    const b = { samples: [{ passed: true }, { passed: false }] } as never;
    expect(checkReview('passed', '', b).note).toBe(text.weigh.err.note);
    expect(checkReview('passed', 'Một cuộn bó lỏng, chấp nhận', b)).toEqual({});
    expect(checkReview(null, '', { samples: [] } as never).result).toBe(text.weigh.err.result);
  });
});

describe('FN-24 bảng giá', () => {
  it('đường giá: giá cao ở trên, giá bằng nhau nằm giữa', () => {
    expect(
      sparkline(
        [
          { price: '1000', effectiveOn: '2026-01-01' },
          { price: '2000', effectiveOn: '2026-02-01' },
        ],
        100,
        40,
      ),
    ).toBe('0,40 100,0');
    expect(sparkline([{ price: '5', effectiveOn: '2026-01-01' }], 100, 40)).toBe('50,20');
  });
});
