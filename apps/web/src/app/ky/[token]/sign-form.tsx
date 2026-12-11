'use client';

import { useEffect, useState, useTransition } from 'react';
import { useRouter } from 'next/navigation';
import { vi } from '@htx/shared';
import { confirmCancelAction, sendOtpAction, signAction, type SignResult } from './actions';
import { SignaturePad, type Strokes } from './signature-pad';

const input = 'h-12 rounded-md border px-3 text-base font-normal';
const errorText = 'text-sm font-normal text-danger';

/** Ô mã xác nhận + nút gửi mã, đếm ngược thời gian được gửi lại. */
function OtpField({
  token,
  email,
  value,
  onChange,
  error,
  onExpired,
}: {
  token: string;
  email: string;
  value: string;
  onChange: (v: string) => void;
  error?: string;
  onExpired: (r: SignResult) => void;
}) {
  const [wait, setWait] = useState(0);
  const [sentTo, setSentTo] = useState<string>();
  const [message, setMessage] = useState<string>();
  const [pending, start] = useTransition();

  useEffect(() => {
    if (wait <= 0) return;
    const t = setTimeout(() => setWait((w) => w - 1), 1000);
    return () => clearTimeout(t);
  }, [wait]);

  function send() {
    start(async () => {
      const r = await sendOtpAction(token);
      if (r.expired) return onExpired(r);
      if (r.sent) {
        setSentTo(r.sent.sentTo);
        setWait(r.sent.resendAfterSeconds);
        setMessage(undefined);
      } else setMessage(r.message);
    });
  }

  const sendLabel = pending
    ? vi.buyerSign.sending
    : wait > 0
      ? vi.buyerSign.resendIn(wait)
      : sentTo
        ? vi.buyerSign.resend
        : vi.buyerSign.sendOtp;

  // Chưa gửi mã: chỉ hiện nút gửi mã (bước 1). Đã gửi: hiện ô nhập mã kèm nút gửi lại (bước 2).
  if (!sentTo) {
    return (
      <div className="flex flex-col gap-1 text-sm font-bold">
        <p>{vi.buyerSign.otp}</p>
        <button
          type="button"
          onClick={send}
          disabled={pending}
          className="h-12 w-full rounded-md border border-primary-border bg-primary-soft px-3 font-bold text-primary disabled:opacity-60"
        >
          {sendLabel}
        </button>
        <p className="text-sm font-normal text-text-muted">{vi.buyerSign.otpHint(email)}</p>
        {error ? <p className={errorText}>{error}</p> : null}
        {message ? <p className={errorText}>{message}</p> : null}
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-1 text-sm font-bold">
      <label htmlFor="otp">{vi.buyerSign.otpEnter}</label>
      <div className="flex gap-2">
        <input
          id="otp"
          inputMode="numeric"
          autoComplete="one-time-code"
          autoFocus
          maxLength={6}
          value={value}
          onChange={(e) => onChange(e.target.value.replace(/\D/g, ''))}
          aria-invalid={Boolean(error)}
          className={`${input} min-w-0 flex-1 tracking-widest ${error ? 'border-danger' : 'border-border'}`}
        />
        <button
          type="button"
          onClick={send}
          disabled={pending || wait > 0}
          className="h-12 flex-none rounded-md border border-primary-border bg-primary-soft px-3 font-bold text-primary disabled:opacity-60"
        >
          {sendLabel}
        </button>
      </div>
      {error ? (
        <p className={errorText}>{error}</p>
      ) : (
        <p className="text-sm font-normal text-text-muted">{vi.buyerSign.otpSent(sentTo)}</p>
      )}
      {message ? <p className={errorText}>{message}</p> : null}
    </div>
  );
}

function useFinish() {
  const router = useRouter();
  const [result, setResult] = useState<SignResult>({});
  function finish(r: SignResult) {
    setResult(r);
    // Đã ký / đã hủy / link hết hạn: tải lại trang để server hiện trạng thái cuối.
    if (r.ok || r.expired) router.refresh();
  }
  return { result, finish };
}

function FormError({ message }: { message?: string }) {
  if (!message) return null;
  return (
    <p
      role="alert"
      className="rounded-md border border-danger-border bg-danger-soft px-3 py-2 text-sm text-danger"
    >
      {message}
    </p>
  );
}

/** Bên mua ký: mã xác nhận, chữ ký, họ tên, tích đồng ý điều khoản (FN-21 B5, AC-02). */
export function SignForm({
  token,
  email,
  buyerName,
}: {
  token: string;
  email: string;
  buyerName: string;
}) {
  const [otp, setOtp] = useState('');
  const [strokes, setStrokes] = useState<Strokes>([]);
  const [name, setName] = useState('');
  const [agreed, setAgreed] = useState(false);
  const [pending, start] = useTransition();
  const { result, finish } = useFinish();
  const errors = result.errors ?? {};
  const ready = otp.length === 6 && strokes.length > 0 && name.trim() !== '' && agreed;

  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        start(async () =>
          finish(
            await signAction(token, { otp, signerName: name, signature: { strokes }, agreed }),
          ),
        );
      }}
    >
      <h2 className="font-extrabold">{vi.buyerSign.buyerBlock(buyerName)}</h2>
      <div className="flex flex-col gap-1">
        <SignaturePad strokes={strokes} onChange={setStrokes} invalid={Boolean(errors.signature)} />
        <div className="flex items-center justify-between gap-2">
          {errors.signature ? (
            <p className={errorText}>{errors.signature}</p>
          ) : (
            <p className="text-sm text-text-muted">{vi.buyerSign.signBox}</p>
          )}
          {strokes.length > 0 ? (
            <button
              type="button"
              onClick={() => setStrokes([])}
              disabled={pending}
              className="min-h-11 shrink-0 rounded-md border border-primary px-3 text-sm font-bold text-primary disabled:border-border disabled:text-text-disabled"
            >
              {vi.buyerSign.clearSignature}
            </button>
          ) : null}
        </div>
      </div>
      <label className="flex flex-col gap-1 text-sm font-bold">
        {vi.buyerSign.signerName}
        <input
          value={name}
          maxLength={100}
          autoComplete="name"
          onChange={(e) => setName(e.target.value)}
          placeholder={vi.buyerSign.signerPlaceholder}
          aria-invalid={Boolean(errors.signerName)}
          className={`${input} ${errors.signerName ? 'border-danger' : 'border-border'}`}
        />
        {errors.signerName ? <span className={errorText}>{errors.signerName}</span> : null}
      </label>
      <label className="flex items-start gap-2 text-sm">
        <input
          type="checkbox"
          checked={agreed}
          onChange={(e) => setAgreed(e.target.checked)}
          className="mt-0.5 size-5 flex-none accent-primary"
        />
        <span>{vi.buyerSign.agree}</span>
      </label>
      {errors.agreed ? <p className={errorText}>{errors.agreed}</p> : null}
      <OtpField
        token={token}
        email={email}
        value={otp}
        onChange={setOtp}
        error={errors.otp}
        onExpired={finish}
      />
      <FormError message={result.message} />
      <button
        type="submit"
        disabled={!ready || pending}
        className="h-12 rounded-md bg-primary font-bold text-white hover:bg-primary-pressed disabled:opacity-60"
      >
        {pending ? vi.buyerSign.sending : vi.buyerSign.submit}
      </button>
    </form>
  );
}

/** Bên mua xác nhận hủy hợp đồng đã ký: mã xác nhận rồi "Đồng ý hủy" (G6-09). */
export function CancelForm({ token, email }: { token: string; email: string }) {
  const [otp, setOtp] = useState('');
  const [pending, start] = useTransition();
  const { result, finish } = useFinish();

  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        start(async () => finish(await confirmCancelAction(token, otp)));
      }}
    >
      <OtpField
        token={token}
        email={email}
        value={otp}
        onChange={setOtp}
        error={result.errors?.otp}
        onExpired={finish}
      />
      <FormError message={result.message} />
      <button
        type="submit"
        disabled={otp.length !== 6 || pending}
        className="h-12 rounded-md bg-danger font-bold text-white hover:bg-danger-strong disabled:opacity-60"
      >
        {pending ? vi.buyerSign.sending : vi.buyerSign.confirmCancel}
      </button>
    </form>
  );
}
