import {
  ApiClientError,
  type ParcelAssigned,
  type StaffInput,
  type StaffProfile,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import { parseArea } from './area';
import { normalizeQty } from './production';

/**
 * Hồ sơ Cán bộ HTX (FN-13): kiểm form trên máy cho nhanh (máy chủ kiểm lại, kể cả trùng CCCD, SĐT) và tách thông tin
 * từ câu nói (G5-03). Không ghi SĐT, CCCD ra log.
 */

export interface StaffForm {
  fullName: string;
  contactPerson: string;
  phone: string;
  nationalId: string;
  hamlet: string;
  cropAreaHa: string;
  livestockAreaHa: string;
  joinedOn: string | null;
  parcelIds: string[];
}

export const emptyStaff = (): StaffForm => ({
  fullName: '',
  contactPerson: '',
  phone: '',
  nationalId: '',
  hamlet: '',
  cropAreaHa: '',
  livestockAreaHa: '',
  joinedOn: null,
  parcelIds: [],
});

export function staffForm(p: StaffProfile): StaffForm {
  return {
    fullName: p.fullName,
    contactPerson: p.contactPerson ?? '',
    phone: p.phone ?? '',
    nationalId: p.nationalId ?? '',
    hamlet: p.hamlet ?? '',
    cropAreaHa: p.cropAreaHa ?? '',
    livestockAreaHa: p.livestockAreaHa ?? '',
    joinedOn: p.joinedOn,
    parcelIds: p.parcels.map((x) => x.id),
  };
}

/** Chỉ giữ chữ số ("0912 345 678" → "0912345678"). */
export const digitsOnly = (s: string) => s.replace(/\D/g, '');

/** Kiểm form ThemHo, SuaHo (FN-13 B4, ngoại lệ); khóa lỗi trùng đường dẫn lỗi của API. */
export function checkStaff(f: StaffForm): Record<string, string> {
  const e: Record<string, string> = {};
  if (!f.fullName.trim()) e.fullName = vi.staff.err.fullName;
  const phone = digitsOnly(f.phone);
  if (!phone) e.phone = vi.staff.err.phoneRequired;
  else if (phone.length !== 10) e.phone = vi.staff.err.phone;
  const id = digitsOnly(f.nationalId);
  if (!id) e.nationalId = vi.staff.err.nationalIdRequired;
  else if (id.length !== 12) e.nationalId = vi.staff.err.nationalId;
  if (f.cropAreaHa.trim() && parseArea(f.cropAreaHa) === null) e.cropAreaHa = vi.staff.err.area;
  if (f.livestockAreaHa.trim() && parseArea(f.livestockAreaHa) === null)
    e.livestockAreaHa = vi.staff.err.area;
  return e;
}

const opt = (s: string) => (s.trim() ? s.trim() : undefined);

export function staffBody(f: StaffForm, id?: string, transfer = false): StaffInput {
  const body: StaffInput = {
    fullName: f.fullName.trim(),
    phone: digitsOnly(f.phone),
    nationalId: digitsOnly(f.nationalId),
    parcelIds: f.parcelIds,
  };
  if (id) body.id = id;
  const contact = opt(f.contactPerson);
  if (contact) body.contactPerson = contact;
  const hamlet = opt(f.hamlet);
  if (hamlet) body.hamlet = hamlet;
  if (f.cropAreaHa.trim()) body.cropAreaHa = normalizeQty(f.cropAreaHa);
  if (f.livestockAreaHa.trim()) body.livestockAreaHa = normalizeQty(f.livestockAreaHa);
  if (f.joinedOn) body.joinedOn = f.joinedOn;
  if (transfer) body.transferParcels = true;
  return body;
}

/** Bật, tắt một thửa trong danh sách thửa phụ trách. */
export function toggleId(ids: readonly string[], id: string): string[] {
  return ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id];
}

// --- Tách thông tin từ câu nói (G5-03) ---

const DIGIT_WORDS: Record<string, string> = {
  không: '0',
  linh: '0',
  một: '1',
  mốt: '1',
  hai: '2',
  ba: '3',
  bốn: '4',
  tư: '4',
  năm: '5',
  lăm: '5',
  sáu: '6',
  bảy: '7',
  bẩy: '7',
  tám: '8',
  chín: '9',
};

/** Đổi chữ số đọc thành số ("không chín một" → "0 9 1"), "phẩy" thành dấu phẩy thập phân. */
export function wordsToDigits(text: string): string {
  return text
    .split(/(\s+|,)/)
    .map((w) => {
      const k = w.toLowerCase();
      if (k in DIGIT_WORDS) return DIGIT_WORDS[k] ?? w;
      if (k === 'phẩy' || k === 'chấm') return '.';
      return w;
    })
    .join('')
    .replace(/(\d)\s+(?=\d)/g, '$1')
    .replace(/(\d)\s*\.\s*(\d)/g, '$1.$2');
}

export interface VoiceField {
  value: string;
  /** Nghi ngờ (số điện thoại không đủ 10 số): tô vàng "Kiểm tra lại số" (BRD FN-13 B3). */
  suspect: boolean;
}

export interface VoiceResult {
  fullName?: VoiceField;
  contactPerson?: VoiceField;
  phone?: VoiceField;
  cropAreaHa?: VoiceField;
  hamlet?: VoiceField;
}

const cap = (s: string) =>
  s
    .trim()
    .split(/\s+/)
    .map((w) => (w ? w.charAt(0).toUpperCase() + w.slice(1) : w))
    .join(' ');

const clean = (s: string) => s.replace(/^[\s,.:]+|[\s,.:]+$/g, '');

/**
 * Tách họ tên, người liên hệ, SĐT, diện tích, ấp từ câu nói, ví dụ "Cán bộ Nguyễn Văn Sáu, liên hệ chị Trần Thị Lan,
 * số không chín một hai ba bốn năm sáu bảy tám, một phẩy tám héc-ta, ấp Ba". Người dùng soát lại trước khi lưu (BR-05).
 */
export function parseVoice(transcript: string): VoiceResult {
  const out: VoiceResult = {};
  const parts = transcript
    .split(/[,;\n]|\.\s/)
    .map(clean)
    .filter(Boolean);
  for (const raw of parts) {
    const p = raw.toLowerCase();
    const hamlet = /^(?:ở\s+)?(ấp|khu phố|khóm)\s+(.+)$/i.exec(raw);
    if (hamlet?.[1] && hamlet[2]) {
      out.hamlet = { value: cap(`${hamlet[1]} ${wordsToDigits(hamlet[2])}`), suspect: false };
      continue;
    }
    const contact = /^(?:người\s+)?liên\s+hệ\s+(?:(?:anh|chị|ông|bà|cô|chú)\s+)?(.+)$/i.exec(raw);
    if (contact?.[1]) {
      out.contactPerson = { value: cap(contact[1]), suspect: false };
      continue;
    }
    const area = /^(?:diện\s+tích\s+)?(.+?)\s*(?:héc[\s-]?ta|hec[\s-]?ta|hécta|ha)$/i.exec(raw);
    if (area?.[1]) {
      const v = wordsToDigits(area[1]).replace(/\s/g, '').replace(',', '.');
      if (/^\d+(\.\d+)?$/.test(v)) {
        out.cropAreaHa = { value: v, suspect: false };
        continue;
      }
    }
    const digits = digitsOnly(
      wordsToDigits(p.replace(/^(?:số\s+điện\s+thoại|sđt|số|điện\s+thoại)\s*/i, '')),
    );
    if (digits.length >= 8 && digits.length === digitsOnly(wordsToDigits(p)).length) {
      out.phone = { value: digits, suspect: digits.length !== 10 || !digits.startsWith('0') };
      continue;
    }
    const name = /^(?:cán\s+bộ|hộ|tên|họ\s+tên|anh|chị|ông|bà)\s+(.+)$/i.exec(raw);
    if (name?.[1] && !out.fullName) {
      out.fullName = { value: cap(name[1]), suspect: false };
      continue;
    }
    if (!out.fullName && !/\d/.test(raw)) out.fullName = { value: cap(raw), suspect: false };
  }
  return out;
}

/** Số thông tin đã hiểu ("Đã hiểu x / 5 thông tin"). */
export const understood = (r: VoiceResult) =>
  [r.fullName, r.contactPerson, r.phone, r.cropAreaHa, r.hamlet].filter(Boolean).length;

/** Điền kết quả giọng nói vào form, giữ ô đã có nếu câu nói không nhắc tới. */
export function applyVoice(f: StaffForm, r: VoiceResult): StaffForm {
  return {
    ...f,
    fullName: r.fullName?.value ?? f.fullName,
    contactPerson: r.contactPerson?.value ?? f.contactPerson,
    phone: r.phone?.value ?? f.phone,
    cropAreaHa: r.cropAreaHa?.value ?? f.cropAreaHa,
    hamlet: r.hamlet?.value ?? f.hamlet,
  };
}

/** Thửa đang có cán bộ khác phụ trách (PARCEL_ASSIGNED): hỏi chuyển sang cán bộ đang lưu (G5-04). */
export function parcelConflicts(err: unknown): ParcelAssigned[] | null {
  if (
    !(err instanceof ApiClientError) ||
    err.code !== 'PARCEL_ASSIGNED' ||
    !Array.isArray(err.details)
  )
    return null;
  return err.details as ParcelAssigned[];
}

export const conflictText = (rows: readonly ParcelAssigned[]) =>
  rows.map((r) => `${r.parcelName}: ${vi.staff.parcelOwner(r.staffName)}`).join('\n');
