'use client';

import Link from 'next/link';
import { vi } from '@htx/shared';
import { DrawerFooter, ErrorBanner, Field, FormGrid, useDrawerForm } from '@/components/admin/form';
import { requestReview } from './actions';

const t = vi.adminData;

/** Ô ghi chú gửi HTX khi "Yêu cầu HTX xem lại" (WebDLNhatKyCT). */
export function ReviewForm({
  entityId,
  path,
  back,
  cancelHref,
}: {
  entityId: string;
  path: string;
  back: string;
  cancelHref: string;
}) {
  const { state, onSubmit, pending } = useDrawerForm(requestReview);
  const err = state.errors ?? {};
  return (
    <form onSubmit={onSubmit} className="flex min-h-0 flex-none flex-col border-t border-divider">
      <input type="hidden" name="entity" value="diary_step" />
      <input type="hidden" name="entityId" value={entityId} />
      <input type="hidden" name="path" value={path} />
      <input type="hidden" name="back" value={back} />
      <ErrorBanner errors={state.errors} message={state.message} />
      <FormGrid>
        <Field
          label={t.reviewField}
          required
          wide
          error={err.note}
          hint={t.reviewNote}
          htmlFor="note"
        >
          <textarea
            id="note"
            name="note"
            rows={3}
            maxLength={1000}
            placeholder={t.reviewPlaceholder}
            aria-invalid={!!err.note || undefined}
            className={`adm-inp py-2.5 ${err.note ? 'adm-inp-bad' : ''}`}
          />
        </Field>
      </FormGrid>
      <DrawerFooter cancelHref={cancelHref} saveLabel={t.reviewSend} pending={pending} />
    </form>
  );
}

export function CloseFooter({ href }: { href: string }) {
  return (
    <div className="flex flex-none justify-end gap-2.5 border-t border-divider px-6 py-3.5">
      <Link href={href} className="adm-btn-sec">
        {t.close}
      </Link>
    </div>
  );
}
