'use client';

import type { FocusEvent, FormEvent, ReactNode } from 'react';

/** Ô ghi xong thì lọc ngay: ô chọn, ô tick. Ô ngày đợi rời ô (gõ từng số năm không lọc giữa chừng). */
function commitsOnChange(el: EventTarget): boolean {
  return (
    el instanceof HTMLSelectElement ||
    (el instanceof HTMLInputElement && (el.type === 'checkbox' || el.type === 'radio'))
  );
}

/**
 * Form lọc GET tự gửi khi đổi lựa chọn (không cần nút Lọc): đổi ô chọn, ô tick thì gửi ngay; ô ngày gửi khi rời ô nếu
 * giá trị đã đổi; ô chữ vẫn gửi bằng Enter.
 */
export function AutoForm({
  children,
  className,
  label,
}: {
  children: ReactNode;
  className?: string;
  label?: string;
}) {
  const onChange = (e: FormEvent<HTMLFormElement>) => {
    if (commitsOnChange(e.target)) e.currentTarget.requestSubmit();
  };
  const onBlur = (e: FocusEvent<HTMLFormElement>) => {
    const el = e.target;
    if (el instanceof HTMLInputElement && el.type === 'date' && el.value !== el.defaultValue) {
      e.currentTarget.requestSubmit();
    }
  };
  return (
    <form className={className} aria-label={label} onChange={onChange} onBlur={onBlur}>
      {children}
    </form>
  );
}
