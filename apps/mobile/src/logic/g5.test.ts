import type { PlanStepOption, StockItem } from '@htx/api-client';
import { vi as text } from '@htx/shared';
import { describe, expect, it } from 'vitest';
import {
  checkIssue,
  checkReceipt,
  countSummary,
  diffOf,
  expiryText,
  formatSigned,
  isExpired,
  issueLines,
  lineAmount,
  parseExpiry,
  parseMoney,
  receiptLines,
  stepLines,
  stockBar,
  sumAmounts,
  canPay,
  type ReceiptLineForm,
} from './inventory';
import {
  applyVoice,
  checkStaff,
  emptyStaff,
  parseVoice,
  staffBody,
  toggleId,
  understood,
  wordsToDigits,
} from './staff';

// Dữ liệu giả, không phải người thật.
const item = (over: Partial<StockItem> = {}): StockItem => ({
  materialId: 'u',
  name: 'Phân Urê',
  group: 'fertilizer',
  unit: 'kg',
  qty: '100',
  minQty: null,
  minCustom: false,
  low: false,
  ...over,
});

describe('FN-13 hồ sơ cán bộ', () => {
  it('kiểm họ tên, SĐT 10 số, CCCD 12 số, diện tích không bắt buộc', () => {
    expect(checkStaff(emptyStaff())).toEqual({
      fullName: text.staff.err.fullName,
      phone: text.staff.err.phoneRequired,
      nationalId: text.staff.err.nationalIdRequired,
    });
    const f = {
      ...emptyStaff(),
      fullName: 'Thử',
      phone: '0912 345',
      nationalId: '0790',
      cropAreaHa: 'abc',
    };
    expect(checkStaff(f)).toEqual({
      phone: text.staff.err.phone,
      nationalId: text.staff.err.nationalId,
      cropAreaHa: text.staff.err.area,
    });
    const ok = { ...f, phone: '0912 345 678', nationalId: '079 000 000 001', cropAreaHa: '1,8' };
    expect(checkStaff(ok)).toEqual({});
    expect(staffBody(ok, 'id-1', true)).toEqual({
      id: 'id-1',
      fullName: 'Thử',
      phone: '0912345678',
      nationalId: '079000000001',
      cropAreaHa: '1.8',
      parcelIds: [],
      transferParcels: true,
    });
  });

  it('chọn, bỏ thửa phụ trách', () => {
    expect(toggleId(['a'], 'b')).toEqual(['a', 'b']);
    expect(toggleId(['a', 'b'], 'a')).toEqual(['b']);
  });

  it('G5-03: tách 5 thông tin từ câu nói, số đọc thành chữ', () => {
    expect(wordsToDigits('không chín một hai')).toBe('0912');
    const r = parseVoice(
      'Cán bộ Nguyễn Văn Sáu, liên hệ chị Trần Thị Lan, số không chín một hai ba bốn năm sáu bảy tám, một phẩy tám héc-ta, ấp Ba',
    );
    expect(r.fullName?.value).toBe('Nguyễn Văn Sáu');
    expect(r.contactPerson?.value).toBe('Trần Thị Lan');
    expect(r.phone).toEqual({ value: '0912345678', suspect: false });
    expect(r.cropAreaHa?.value).toBe('1.8');
    expect(r.hamlet?.value).toBe('Ấp 3');
    expect(understood(r)).toBe(5);
    const f = applyVoice({ ...emptyStaff(), nationalId: '079000000001' }, r);
    expect(f.phone).toBe('0912345678');
    expect(f.nationalId).toBe('079000000001');
  });

  it('G5-03: số máy nhận sẵn dạng chữ số; thiếu số thì đánh dấu kiểm tra lại', () => {
    const r = parseVoice('Lê Văn Bảy, 0912 345 67, 2 ha, ấp 3');
    expect(r.fullName?.value).toBe('Lê Văn Bảy');
    expect(r.phone).toEqual({ value: '091234567', suspect: true });
    expect(r.cropAreaHa?.value).toBe('2');
    expect(r.hamlet?.value).toBe('Ấp 3');
  });
});

describe('FN-18 phiếu nhập', () => {
  const line = (over: Partial<ReceiptLineForm> = {}): ReceiptLineForm => ({
    key: 'k',
    materialId: 'u',
    qty: '40',
    price: '850.000',
    lot: '',
    expiry: '',
    ...over,
  });

  it('BR-01: thành tiền = số lượng × đơn giá, làm tròn tới đồng', () => {
    expect(parseMoney('850.000')).toBe(850000n);
    expect(lineAmount('40', '850000')).toBe(34000000n);
    expect(lineAmount('10,5', '85000')).toBe(892500n);
    expect(lineAmount('10.5', '85000')).toBe(892500n);
    expect(lineAmount('0.333', '10')).toBe(3n);
    expect(
      sumAmounts([
        { qty: '500', price: '12000' },
        { qty: '10.5', price: '85000' },
      ]),
    ).toBe(6892500n);
  });

  it('AC-02, G5-12: HSD tháng/năm, quá hạn khi trước tháng nhập', () => {
    expect(parseExpiry('11/2027')).toBe('2027-11');
    expect(parseExpiry('13/2027')).toBeNull();
    expect(expiryText('2027-11')).toBe('11/2027');
    expect(isExpired('2026-11', '2026-12-08')).toBe(true);
    expect(isExpired('2026-12', '2026-12-08')).toBe(false);
  });

  it('kiểm form: Mua bắt buộc đơn giá, được cấp để trống; lỗi theo dòng', () => {
    expect(checkReceipt('purchase', '2026-12-08', [], null)).toEqual({
      lines: text.receipt.err.lines,
    });
    const e = checkReceipt(
      'purchase',
      '2026-12-08',
      [line({ materialId: null, qty: '0', price: '' }), line({ expiry: '11/2026' })],
      '',
    );
    expect(e).toEqual({
      reason: text.receipt.err.reason,
      'lines.0.materialId': text.receipt.err.material,
      'lines.0.qty': text.receipt.err.qty,
      'lines.0.unitPrice': text.receipt.err.price,
      'lines.1.expiry': text.receipt.err.expired,
    });
    expect(checkReceipt('supplied', '2026-12-08', [line({ price: '' })], null)).toEqual({});
    expect(receiptLines([line({ lot: 'LO-1', expiry: '12/2027', qty: '1,5' })])).toEqual([
      { materialId: 'u', qty: '1.5', unitPrice: '850000', lotNo: 'LO-1', expiry: '2027-12' },
    ]);
  });
});

describe('FN-19 phiếu xuất', () => {
  const base = {
    purpose: 'other' as const,
    planId: null,
    stepId: null,
    staffId: 's',
    reason: 'Cho mượn',
    payment: null,
  };

  it('AC-01: không xuất quá tồn, cộng mọi dòng cùng vật tư', () => {
    const stock = [item()];
    expect(checkIssue(base, [{ key: 'a', materialId: 'u', qty: '100', price: '' }], stock)).toEqual(
      {},
    );
    const e = checkIssue(
      base,
      [
        { key: 'a', materialId: 'u', qty: '60', price: '' },
        { key: 'b', materialId: 'u', qty: '50', price: '' },
      ],
      stock,
    );
    expect(e['lines.0.qty']).toBe(text.issue.err.stock('100', 'kg'));
    expect(e['lines.1.qty']).toBe(text.issue.err.stock('100', 'kg'));
  });

  it('B2–B4: thiếu người nhận, kế hoạch, bước, lý do, giá bán, thanh toán', () => {
    const lines = [{ key: 'a', materialId: 'u', qty: '1', price: '' }];
    expect(checkIssue({ ...base, staffId: null, reason: ' ' }, lines, [item()])).toEqual({
      staffId: text.issue.err.receiver,
      reason: text.issue.err.reason,
    });
    expect(checkIssue({ ...base, purpose: 'plan', planId: 'p' }, lines, [item()])).toEqual({
      stepId: text.issue.err.step,
    });
    expect(checkIssue({ ...base, purpose: 'sale', staffId: null }, lines, [item()])).toEqual({
      staffId: text.issue.err.buyer,
      payment: text.issue.err.payment,
      'lines.0.unitPrice': text.issue.err.price,
    });
    expect(
      issueLines('sale', [{ key: 'a', materialId: 'u', qty: '2,5', price: '12.500' }]),
    ).toEqual([{ materialId: 'u', qty: '2.5', unitPrice: '12500' }]);
  });

  it('G5-10: chọn bước thì gợi ý vật tư của bước với số định mức', () => {
    const step: PlanStepOption = {
      id: 's',
      position: 2,
      name: 'Bón phân',
      dueOn: '2026-11-25',
      materials: [
        { materialId: 'u', materialName: 'Phân Urê', unit: 'kg', qtyPerHa: '50', norm: '3000' },
      ],
    };
    let n = 0;
    expect(stepLines(step, () => `k${++n}`)).toEqual([
      { key: 'k1', materialId: 'u', qty: '3000', price: '' },
    ]);
  });

  it('G5-06: ghi đã thu không vượt số còn nợ', () => {
    expect(canPay('300000', '300.000')).toBe(true);
    expect(canPay('300000', '300001')).toBe(false);
    expect(canPay('300000', '0')).toBe(false);
  });
});

describe('FN-17 tồn kho, kiểm kê', () => {
  it('BR-02: thanh tồn theo mức tối thiểu', () => {
    expect(stockBar(item({ qty: '100', minQty: '100' }))).toBe(0.5);
    expect(stockBar(item({ qty: '500', minQty: '100' }))).toBe(1);
    expect(stockBar(item({ qty: '0', minQty: null }))).toBe(0);
  });

  it('AC-02: lệch = thực tế − hệ thống; dòng lệch thiếu lý do được đếm', () => {
    expect(diffOf('100', '95')).toBe(-5000n);
    expect(formatSigned(-5000n)).toBe('-5');
    expect(diffOf('100', '')).toBeNull();
    const lines = [
      { materialId: 'a', systemQty: '100' },
      { materialId: 'b', systemQty: '10' },
      { materialId: 'c', systemQty: '7' },
    ];
    const s = countSummary(lines, {
      a: { actual: '95', reason: null, note: '' },
      b: { actual: '10', reason: null, note: '' },
      c: { actual: '', reason: null, note: '' },
    });
    expect(s).toEqual({ counted: 2, diffs: 1, missingReason: ['a'] });
    expect(
      countSummary(lines, { a: { actual: '95', reason: 'natural_loss', note: '' } }).missingReason,
    ).toEqual([]);
  });
});
