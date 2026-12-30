'use client';

import Link from 'next/link';
import { type FormEvent, type ReactNode, startTransition, useActionState, useId } from 'react';
import { groupMoneyInput, vi } from '@htx/shared';

type FormAction = (prev: FormState, form: FormData) => Promise<FormState>;
interface FormState {
  errors?: Record<string, string>;
  message?: string;
}

/**
 * Gửi form qua Server Action mà không để React xóa trắng các ô sau khi gửi (mặc định của form action), để khi API
 * báo lỗi người dùng sửa đúng chỗ tô đỏ rồi lưu lại.
 */
export function useDrawerForm(fn: FormAction) {
  const [state, action, pending] = useActionState<FormState, FormData>(fn, {});
  const onSubmit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    startTransition(() => action(data));
  };
  return { state, action, onSubmit, pending };
}

/**
 * Banner đỏ đầu drawer khi API trả lỗi: số chỗ cần sửa kèm từng câu lỗi, vì máy chủ có thể trả lỗi cho trường không có
 * ô trên form (nếu chỉ ghi "đã tô đỏ" thì người dùng không biết ô nào).
 */
export function ErrorBanner({
  errors,
  message,
}: {
  errors?: Record<string, string>;
  message?: string;
}) {
  const n = errors ? Object.keys(errors).length : 0;
  if (!n && !message) return null;
  return (
    <div
      role="alert"
      className="mx-6 mt-4 flex gap-2.5 rounded-md border border-danger-border bg-danger-soft px-3.5 py-2.5 text-[13px] text-danger-strong"
    >
      <span>
        <b className="text-danger">{vi.admin.errorBanner}</b> {n ? vi.admin.errorCount(n) : message}
        {n && errors ? (
          <ul className="mt-1 list-disc pl-5">
            {[...new Set(Object.values(errors))].map((m) => (
              <li key={m}>{m}</li>
            ))}
          </ul>
        ) : null}
      </span>
    </div>
  );
}

/** Dải gợi ý: xanh khi tạo mới, xám khi sửa. */
export function Strip({ children, grey }: { children: ReactNode; grey?: boolean }) {
  return (
    <div
      className={`mx-6 mt-4 rounded-md px-3.5 py-2.5 text-[13px] ${grey ? 'bg-background text-text-muted' : 'bg-primary-soft text-primary-pressed'}`}
    >
      {children}
    </div>
  );
}

export function FormGrid({ children }: { children: ReactNode }) {
  return (
    // relative: ô radio/checkbox ẩn (sr-only, absolute) neo vào vùng cuộn này, nên khi được focus trình duyệt chỉ
    // cuộn trong form, không cuộn khung trang Admin (lỗi drawer bị đẩy lên khi bấm quyền ở dòng dưới).
    <div className="relative grid flex-1 grid-cols-2 content-start max-md:grid-cols-1 gap-x-4 gap-y-3.5 overflow-y-auto px-6 py-[18px]">
      {children}
    </div>
  );
}

/** Một ô trong form: nhãn, dấu * bắt buộc, câu lỗi hoặc gợi ý. */
export function Field({
  label,
  required,
  error,
  hint,
  wide,
  htmlFor,
  children,
}: {
  label: string;
  required?: boolean;
  error?: string;
  hint?: string;
  wide?: boolean;
  htmlFor?: string;
  children: ReactNode;
}) {
  const labelId = useId();
  const text = (
    <>
      {label}
      {required ? <span className="ml-0.5 text-danger">*</span> : null}
    </>
  );
  // Không có ô nhập đích (nhóm chip, nhiều ô): khung là nhóm có tên theo nhãn, nhãn không dùng thẻ <label>.
  const group = htmlFor ? {} : { role: 'group', 'aria-labelledby': labelId };
  return (
    <div className={`flex flex-col gap-1.5 ${wide ? 'md:col-span-2' : ''}`} {...group}>
      {htmlFor ? (
        <label id={labelId} htmlFor={htmlFor} className="text-[13px] font-bold">
          {text}
        </label>
      ) : (
        <span id={labelId} className="text-[13px] font-bold">
          {text}
        </span>
      )}
      {children}
      {error ? (
        <span className="text-xs font-semibold text-danger">{error}</span>
      ) : hint ? (
        <span className="text-xs text-text-muted">{hint}</span>
      ) : null}
    </div>
  );
}

/** Ô nhập có đơn vị phía sau. */
export function Input({
  name,
  id,
  defaultValue,
  placeholder,
  unit,
  bad,
  type = 'text',
  inputMode,
  onChange,
}: {
  name: string;
  id?: string;
  defaultValue?: string | number;
  placeholder?: string;
  unit?: string;
  bad?: boolean;
  type?: string;
  inputMode?: 'decimal' | 'numeric' | 'text';
  /** Gọi với giá trị vừa gõ, khi ô khác trên form phụ thuộc ô này. */
  onChange?: (value: string) => void;
}) {
  return (
    <div className={`adm-inp flex items-center gap-2 ${bad ? 'adm-inp-bad' : ''}`}>
      <input
        id={id ?? name}
        name={name}
        type={type}
        inputMode={inputMode}
        onChange={onChange ? (e) => onChange(e.target.value) : undefined}
        defaultValue={defaultValue}
        placeholder={placeholder}
        aria-invalid={bad || undefined}
        className="min-w-0 flex-1 bg-transparent py-2.5 outline-none placeholder:text-text-disabled"
      />
      {unit ? <span className="flex-none text-text-muted">{unit}</span> : null}
    </div>
  );
}

/** Nhóm lại chữ số khi gõ ("850000" → "850.000"), giữ con trỏ sau đúng chữ số vừa gõ. */
function regroupMoney(e: FormEvent<HTMLInputElement>) {
  const el = e.currentTarget;
  const caret = el.selectionStart ?? el.value.length;
  const digitsBefore = el.value.slice(0, caret).replace(/\D/g, '').length;
  const next = groupMoneyInput(el.value);
  if (next === el.value) return;
  el.value = next;
  let pos = 0;
  for (let seen = 0; pos < next.length && seen < digitsBefore; pos++) {
    if (/\d/.test(next.charAt(pos))) seen++;
  }
  el.setSelectionRange(pos, pos);
}

/** Ô nhập tiền (số nguyên đồng): hiện dấu chấm hàng nghìn; Server Action đọc bằng moneyField (bỏ dấu chấm). */
export function MoneyInput({
  name,
  defaultValue,
  unit,
  bad,
}: {
  name: string;
  defaultValue?: string;
  unit?: string;
  bad?: boolean;
}) {
  return (
    <div className={`adm-inp flex items-center gap-2 ${bad ? 'adm-inp-bad' : ''}`}>
      <input
        id={name}
        name={name}
        type="text"
        inputMode="numeric"
        autoComplete="off"
        defaultValue={groupMoneyInput(defaultValue)}
        onInput={regroupMoney}
        aria-invalid={bad || undefined}
        className="min-w-0 flex-1 bg-transparent py-2.5 outline-none placeholder:text-text-disabled"
      />
      {unit ? <span className="flex-none text-text-muted">{unit}</span> : null}
    </div>
  );
}

export function Select({
  name,
  id,
  defaultValue,
  bad,
  options,
  placeholder,
  onChange,
}: {
  name: string;
  id?: string;
  defaultValue?: string;
  bad?: boolean;
  options: readonly { value: string; label: string }[];
  placeholder?: string;
  onChange?: (value: string) => void;
}) {
  return (
    <select
      id={id ?? name}
      name={name}
      defaultValue={defaultValue ?? ''}
      aria-invalid={bad || undefined}
      onChange={onChange ? (e) => onChange(e.target.value) : undefined}
      className={`adm-inp ${bad ? 'adm-inp-bad' : ''}`}
    >
      {placeholder !== undefined ? <option value="">{placeholder}</option> : null}
      {options.map((o) => (
        <option key={o.value} value={o.value}>
          {o.label}
        </option>
      ))}
    </select>
  );
}

/** Nhóm chip chọn (radio hoặc checkbox) gửi theo form. */
export function Chips({
  name,
  options,
  defaultValue,
  multiple,
  bad,
  label,
  onChange,
}: {
  name: string;
  options: readonly { value: string; label: string }[];
  defaultValue?: string | string[];
  multiple?: boolean;
  bad?: boolean;
  /** Tên nhóm khi dùng ngoài Field (trong Field, khung Field đã là nhóm có tên). */
  label?: string;
  /** Gọi với giá trị vừa chọn (chỉ dùng cho chọn một). */
  onChange?: (value: string) => void;
}) {
  const selected = new Set(
    Array.isArray(defaultValue) ? defaultValue : defaultValue ? [defaultValue] : [],
  );
  return (
    <div
      className="flex flex-wrap gap-2"
      {...(label ? { role: 'group', 'aria-label': label } : {})}
    >
      {options.map((o) => (
        <label key={o.value} className="cursor-pointer">
          <input
            type={multiple ? 'checkbox' : 'radio'}
            name={name}
            value={o.value}
            defaultChecked={selected.has(o.value)}
            onChange={onChange ? (e) => onChange(e.target.value) : undefined}
            className="peer sr-only"
          />
          <span
            className={`adm-chip inline-flex items-center peer-checked:border-primary peer-checked:bg-primary peer-checked:text-surface peer-focus-visible:ring-2 peer-focus-visible:ring-primary-border ${bad ? 'border-danger' : ''}`}
          >
            {o.label}
          </span>
        </label>
      ))}
    </div>
  );
}

/** Vùng thao tác nguy hiểm cuối form (ẩn, đóng, xóa). */
export function DangerZone({ note, children }: { note: string; children: ReactNode }) {
  return (
    <div className="md:col-span-2 mt-1 flex items-center gap-3 rounded-md border border-danger-border bg-danger-soft px-3.5 py-3">
      <span className="flex-1 text-[13px] text-text-muted">{note}</span>
      {children}
    </div>
  );
}

export const dangerButton =
  'h-9 cursor-pointer rounded-md border-[1.5px] border-danger-border bg-surface px-3.5 text-[13px] font-bold text-danger';

/** Chân drawer: Hủy và Lưu. */
export function DrawerFooter({
  cancelHref,
  saveLabel,
  pending,
  form,
}: {
  cancelHref: string;
  saveLabel: string;
  pending?: boolean;
  form?: string;
}) {
  return (
    <div className="flex flex-none justify-end gap-2.5 border-t border-divider px-6 py-3.5">
      <Link href={cancelHref} className="adm-btn-sec">
        {vi.common.cancel}
      </Link>
      <button type="submit" form={form} className="adm-btn" disabled={pending}>
        {pending ? vi.common.loading : saveLabel}
      </button>
    </div>
  );
}
