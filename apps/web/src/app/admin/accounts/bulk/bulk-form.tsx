'use client';

import Link from 'next/link';
import { type ChangeEvent, type FormEvent, startTransition, useActionState, useState } from 'react';
import type { BulkCheck, BulkResult } from '@htx/api-client';
import { vi } from '@htx/shared';
import { ErrorBanner } from '@/components/admin/form';
import { type BulkState, submitBulk } from './actions';
import { ErrorRows, Icon, Notes, Stat, Step } from './bulk-parts';

const t = vi.bulk;
const XLSX = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';
const card = 'rounded-lg bg-surface px-[22px] py-6 shadow-sm';

/** Nút tải file base64 trả về từ API; trình duyệt tự lưu, server không giữ file. */
function Download({
  data,
  name,
  label,
  primary,
}: {
  data: string;
  name: string;
  label: string;
  primary?: boolean;
}) {
  return (
    <a
      href={`data:${XLSX};base64,${data}`}
      download={name}
      className={primary ? 'adm-btn' : 'adm-btn-sec'}
    >
      <Icon name="download" />
      {label}
    </a>
  );
}

/** Kết quả sau khi tạo: số tài khoản đã tạo, file kết quả (mật khẩu khi OTP Tắt), file dòng lỗi. */
function Done({ r, otpOn, listHref }: { r: BulkResult; otpOn: boolean; listHref: string }) {
  return (
    <section className={`${card} flex flex-col gap-5`}>
      <div className="flex items-center gap-4">
        <span
          aria-hidden
          className="flex size-12 flex-none items-center justify-center rounded-full bg-success-soft text-primary"
        >
          <Icon name="check" size={26} />
        </span>
        <div className="flex flex-col gap-0.5">
          <b className="text-xl">{t.doneTitle(r.created)}</b>
          <span className="text-[13px] text-text-muted">
            {otpOn ? t.doneEmails(r.emailsSent) : t.resultOnce}
          </span>
        </div>
      </div>
      <div className="flex flex-wrap gap-2">
        {r.resultFile ? (
          <Download
            data={r.resultFile}
            name="ket-qua-tao-tai-khoan.xlsx"
            label={t.resultFile}
            primary
          />
        ) : null}
        {r.errorFile ? (
          <Download data={r.errorFile} name="dong-loi.xlsx" label={t.errorFile} />
        ) : null}
        <Link href={listHref} className="adm-btn-sec">
          {t.back}
        </Link>
      </div>
      {r.errors.length > 0 ? (
        <>
          <p className="text-[13px] text-text-muted">{t.doneSub}</p>
          <ErrorRows rows={r.errors} />
        </>
      ) : null}
    </section>
  );
}

/** Ô chọn file dạng vùng thả: hiện tên file đã chọn. */
function FilePicker({
  name,
  bad,
  onChange,
}: {
  name: string | null;
  bad: boolean;
  onChange: (e: ChangeEvent<HTMLInputElement>) => void;
}) {
  const tone = bad
    ? 'border-danger bg-danger-soft'
    : name
      ? 'border-primary-border bg-row-highlight'
      : 'border-border bg-surface-alt hover:border-primary-border hover:bg-row-highlight';
  return (
    <label
      htmlFor="file"
      className={`flex cursor-pointer items-center gap-4 rounded-lg border-[1.5px] border-dashed px-5 py-4 transition-colors focus-within:border-primary ${tone}`}
    >
      <span
        aria-hidden
        className="flex size-11 flex-none items-center justify-center rounded-md bg-surface text-primary shadow-sm"
      >
        <Icon name={name ? 'file' : 'upload'} size={22} />
      </span>
      <span className="flex min-w-0 flex-col gap-0.5">
        <b className="truncate text-sm">{name ?? t.pick}</b>
        <span className="text-[13px] text-text-muted">{name ? t.pickChange : t.pickSub}</span>
      </span>
      <input
        id="file"
        name="file"
        type="file"
        accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
        className="sr-only"
        onChange={onChange}
      />
    </label>
  );
}

/** Kết quả kiểm file: ba ô số liệu, nút tạo các dòng hợp lệ, bảng dòng lỗi. */
function CheckResult({
  check,
  pending,
  onCreate,
}: {
  check: BulkCheck;
  pending: boolean;
  onCreate: () => void;
}) {
  const bad = check.total - check.valid;
  const label = pending ? t.creating : check.valid === 0 ? t.noneValid : t.create(check.valid);
  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-3 gap-3 max-md:grid-cols-1">
        <Stat label={t.statTotal} value={check.total} />
        <Stat label={t.statValid} value={check.valid} tone="ok" />
        <Stat label={t.statError} value={bad} tone="err" />
      </div>
      {bad === 0 && check.total > 0 ? (
        <p className="text-sm font-bold text-primary">{t.allValid}</p>
      ) : null}
      <div>
        <button
          type="button"
          className="adm-btn"
          disabled={pending || check.valid === 0}
          onClick={onCreate}
        >
          {label}
        </button>
      </div>
      <ErrorRows rows={check.errors} />
    </div>
  );
}

/** Màn Tạo tài khoản hàng loạt (FN-08 B4, B5): tải mẫu, chọn file, kiểm, tạo, tải file kết quả và dòng lỗi. */
export function BulkForm({ otpOn, listHref }: { otpOn: boolean; listHref: string }) {
  const [state, action, pending] = useActionState<BulkState, FormData>(submitBulk, {});
  const [fileName, setFileName] = useState<string | null>(null);
  // Đổi file sau khi kiểm thì kết quả cũ không còn đúng: ẩn đi, chờ kiểm lại.
  const [checkedFile, setCheckedFile] = useState<string | null>(null);
  const [form, setForm] = useState<HTMLFormElement | null>(null);

  const send = (intent: 'check' | 'create') => {
    if (!form) return;
    const data = new FormData(form);
    data.set('intent', intent);
    if (intent === 'check') setCheckedFile(fileName);
    startTransition(() => action(data));
  };
  const onSubmit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    send('check');
  };
  const onFile = (e: ChangeEvent<HTMLInputElement>) => {
    setFileName(e.target.files?.[0]?.name ?? null);
  };

  if (state.result) {
    return <Done r={state.result} otpOn={otpOn} listHref={listHref} />;
  }

  const fresh = state.check && checkedFile === fileName ? state.check : undefined;
  const stale = Boolean(state.check) && !fresh;
  return (
    <div className="grid gap-4 xl:grid-cols-[minmax(0,2fr)_minmax(280px,1fr)]">
      <form ref={setForm} onSubmit={onSubmit} className={`${card} flex flex-col gap-4`}>
        <ErrorBanner errors={state.errors} message={state.message} />
        <ol className="flex flex-col">
          <Step n={1} title={t.stepTemplate} hint={t.stepTemplateHint}>
            <div>
              <a href="/admin/accounts/bulk/template" className="adm-btn-sec">
                <Icon name="download" />
                {t.template}
              </a>
            </div>
          </Step>
          <Step n={2} title={t.stepFile} hint={t.stepFileHint} done={Boolean(fileName)}>
            <FilePicker name={fileName} bad={Boolean(state.errors?.file)} onChange={onFile} />
            {state.errors?.file ? (
              <p className="text-[13px] text-danger">{state.errors.file}</p>
            ) : null}
            <div>
              <button className="adm-btn" disabled={pending || !fileName}>
                {pending && !fresh ? t.checking : t.check}
              </button>
            </div>
          </Step>
          <Step n={3} title={t.stepCreate} hint={t.stepCreateHint} done={false} last>
            {fresh ? (
              <CheckResult check={fresh} pending={pending} onCreate={() => send('create')} />
            ) : (
              <p className="rounded-md bg-surface-alt px-4 py-3 text-[13px] text-text-muted">
                {stale ? t.staleCheck : t.waitCheck}
              </p>
            )}
          </Step>
        </ol>
      </form>
      <Notes otpOn={otpOn} />
    </div>
  );
}
