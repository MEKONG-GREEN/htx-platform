'use server';

import {
  ApiClientError,
  publicContractConfirmCancel,
  publicContractSendOtp,
  publicContractSign,
  type OtpSent,
  type Signature,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import '@/lib/api';

/** Kết quả trả cho form bên mua: lỗi theo trường (otp, signerName, signature, agreed) và câu chung. */
export interface SignResult {
  ok?: boolean;
  errors?: Record<string, string>;
  message?: string;
  expired?: boolean;
}

function toResult(err: unknown): SignResult {
  if (!(err instanceof ApiClientError)) throw err;
  if (err.code === 'LINK_EXPIRED') return { expired: true, message: err.message };
  const errors: Record<string, string> = {};
  if (Array.isArray(err.details)) {
    for (const d of err.details as { path?: unknown; message?: unknown }[]) {
      if (typeof d.path === 'string' && typeof d.message === 'string') {
        errors[d.path.split('.')[0] ?? d.path] ??= d.message;
      }
    }
  }
  if (err.code === 'OTP_INVALID') errors.otp = err.message;
  return {
    errors,
    message: Object.keys(errors).length > 0 ? undefined : err.message || vi.error.INTERNAL_ERROR,
  };
}

export async function sendOtpAction(token: string): Promise<SignResult & { sent?: OtpSent }> {
  try {
    const { data } = await publicContractSendOtp(token, {}, { cache: 'no-store' });
    return { ok: true, sent: data };
  } catch (err) {
    return toResult(err);
  }
}

export async function signAction(
  token: string,
  input: { otp: string; signerName: string; signature: Signature; agreed: boolean },
): Promise<SignResult> {
  try {
    await publicContractSign(token, input, { cache: 'no-store' });
    return { ok: true };
  } catch (err) {
    return toResult(err);
  }
}

export async function confirmCancelAction(token: string, otp: string): Promise<SignResult> {
  try {
    await publicContractConfirmCancel(token, { otp }, { cache: 'no-store' });
    return { ok: true };
  } catch (err) {
    return toResult(err);
  }
}
