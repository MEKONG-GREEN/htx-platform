'use client';

import Link from 'next/link';
import { type FormEvent, startTransition, useActionState, useRef } from 'react';
import type { BulkRowError } from '@htx/api-client';
import { vi } from '@htx/shared';
import { ErrorBanner, Field, Strip } from '@/components/admin/form';
import { Cell, EmptyRow, Row, Table } from '@/components/admin/ui';
import { type BulkState, submitBulk } from './actions';

const t = vi.bulk;
const XLSX = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';
const TEMPLATE = '70px minmax(0,1.2fr) minmax(0,1fr) minmax(0,2.4fr)';

function ErrorRows({ rows }: { rows: BulkRowError[] }) {
  if (rows.length === 0) return null;
  return (
    <>
      <p className="mt-4 text-sm font-semibold text-danger">{t.errorsTitle(rows.length)}</p>
      <Table cols={t.errorCols} template={TEMPLATE}>
        {rows.map((r) => (
          <Row key={r.row} template={TEMPLATE}>
            <Cell first>{r.row}</Cell>
            <Cell>{r.fullName}</Cell>
            <Cell>{r.phone}</Cell>
            <Cell>{r.message}</Cell>
          </Row>
        ))}
      </Table>
    </>
  );
}

/** Nút tải file base64 trả về từ API; trình duyệt tự lưu, server không giữ file. */
function Download({ data, name, label }: { data: string; name: string; label: string }) {
  return (
    <a href={`data:${XLSX};base64,${data}`} download={name} className="adm-btn">
      {label}
    </a>
  );
}

/** Màn Tạo tài khoản hàng loạt (FN-08 B4, B5): tải mẫu, kiểm file, tạo, tải file kết quả và dòng lỗi. */
export function BulkForm({ otpOn, listHref }: { otpOn: boolean; listHref: string }) {
  const [state, action, pending] = useActionState<BulkState, FormData>(submitBulk, {});
  const formRef = useRef<HTMLFormElement>(null);
  const send = (form: HTMLFormElement | null, intent: 'check' | 'create') => {
    if (!form) return;
    const data = new FormData(form);
    data.set('intent', intent);
    startTransition(() => action(data));
  };
  const onCheck = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    send(e.currentTarget, 'check');
  };

  if (state.result) {
    const r = state.result;
    return (
      <div className="flex flex-col gap-3">
        <p className="text-lg font-semibold">{t.doneTitle(r.created)}</p>
        {otpOn ? <p>{t.doneEmails(r.emailsSent)}</p> : <Strip>{t.resultOnce}</Strip>}
        <div className="flex flex-wrap gap-2">
          {r.resultFile ? (
            <Download data={r.resultFile} name="ket-qua-tao-tai-khoan.xlsx" label={t.resultFile} />
          ) : null}
          {r.errorFile ? (
            <Download data={r.errorFile} name="dong-loi.xlsx" label={t.errorFile} />
          ) : null}
          <Link href={listHref} className="adm-btn-sec">
            {t.back}
          </Link>
        </div>
        <ErrorRows rows={r.errors} />
      </div>
    );
  }

  const check = state.check;
  return (
    <form ref={formRef} onSubmit={onCheck} className="flex flex-col gap-4">
      <Strip grey>{otpOn ? t.otpOnNote : t.otpOffNote}</Strip>
      <ErrorBanner errors={state.errors} message={state.message} />
      <div className="flex items-center gap-3">
        <span>{t.step1}</span>
        <a href="/admin/accounts/bulk/template" className="adm-btn-sec">
          {t.template}
        </a>
      </div>
      <p>{t.step2}</p>
      <Field label={t.file} required error={state.errors?.file} htmlFor="file">
        <input id="file" name="file" type="file" accept=".xlsx" className="adm-inp" />
      </Field>
      <div className="flex gap-2">
        <button className="adm-btn-sec" disabled={pending}>
          {pending ? t.checking : t.check}
        </button>
        {check ? (
          <button
            type="button"
            className="adm-btn"
            disabled={pending || check.valid === 0}
            onClick={() => send(formRef.current, 'create')}
          >
            {pending ? t.creating : check.valid === 0 ? t.noneValid : t.create(check.valid)}
          </button>
        ) : null}
      </div>
      {check ? (
        <>
          <p className="font-semibold">{t.checked(check.valid, check.total)}</p>
          {check.errors.length === 0 ? null : <ErrorRows rows={check.errors} />}
        </>
      ) : null}
      {check && check.total === 0 ? (
        <Table cols={t.errorCols} template={TEMPLATE}>
          <EmptyRow text={vi.common.empty} />
        </Table>
      ) : null}
    </form>
  );
}
