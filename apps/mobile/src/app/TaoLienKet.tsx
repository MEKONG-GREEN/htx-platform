import * as Crypto from 'expo-crypto';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import type { Link, LinkDataType, LinkInput, LinkMonths } from '@htx/api-client';
import { ENUMS, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { SelectField } from '@/components/SelectField';
import { TextField } from '@/components/TextField';
import { FieldError, FieldLabel, GreyStrip } from '@/components/listParts';
import { Chips, MultiChips } from '@/components/production';
import {
  AppBar,
  Card,
  ErrorBanner,
  GhostButton,
  LoadError,
  Loading,
  Screen,
  Strip,
} from '@/components/ui';
import { useCreateLink, useLink, useLinkOptions } from '@/hooks/useLink';
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { checkLink, linkOptionsError, toggleType, type LinkForm } from '@/logic/link';
import { queuedText, type QueuedReason } from '@/logic/outbox';

const MONTHS: LinkMonths[] = [3, 6, 12];

/**
 * Xin liên kết dữ liệu (TaoLienKet, FN-26 B2), trạng thái lỗi LienKetLoi. Mở với parentId là "Xin thêm dữ liệu" trên
 * liên kết đang chạy (G7-16): HTX cố định, chỉ chọn loại chưa có, thời hạn giữ theo liên kết cũ.
 */
export default function TaoLienKet() {
  const { parentId } = useLocalSearchParams<{ parentId?: string }>();
  const parent = useLink(parentId);
  if (parentId && parent.isPending) return <Loading />;
  if (parentId && parent.isLoadingError) return <LoadError onRetry={() => void parent.refetch()} />;
  return <Form parent={parentId ? parent.data : undefined} />;
}

function Form({ parent }: { parent: Link | undefined }) {
  const opts = useLinkOptions();
  const create = useCreateLink();
  const [id] = useState(() => Crypto.randomUUID());
  const [f, setF] = useState<LinkForm>({
    ownerHtxId: parent?.owner.id ?? null,
    dataTypes: [],
    months: parent?.months ?? null,
    reason: '',
  });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  const set = (patch: Partial<LinkForm>) => setF((v) => ({ ...v, ...patch }));
  // Không lấy được danh sách HTX (chưa đồng ý điều khoản, mất mạng…): báo lý do thay vì để ô chọn trống.
  const optsError = !parent && opts.isError ? linkOptionsError(opts.error) : null;
  const types = ENUMS.linkDataType.filter((t) => !parent?.dataTypes.includes(t));

  const htxOptions = parent
    ? [
        {
          value: parent.owner.id,
          label: vi.link.htxOption(parent.owner.name, parent.owner.provinceName),
        },
      ]
    : (opts.data ?? []).map((h) => ({
        value: h.id,
        label: vi.link.htxOption(h.name, h.provinceName),
      }));

  const send = () => {
    const e = checkLink(f);
    setErrors(e);
    setBanner(errorCount(e) > 0 ? vi.form.errorCountSave(errorCount(e)) : null);
    if (errorCount(e) > 0 || !f.ownerHtxId || !f.months) return;
    const body: LinkInput = {
      id,
      ownerHtxId: f.ownerHtxId,
      dataTypes: f.dataTypes,
      months: f.months,
      ...(f.reason.trim() ? { reason: f.reason.trim() } : {}),
      ...(parent ? { parentId: parent.id } : {}),
    };
    create.mutate(body, {
      onError: (err) => {
        const fe = fieldErrors(err);
        setErrors(fe);
        setBanner(errorCount(fe) > 0 ? errorListText(fe) : loginErrorText(err));
      },
      onSuccess: (r) => {
        if (r.status === 'queued') setQueued(r.reason);
        else router.replace({ pathname: '/LienKetXong', params: { id } });
      },
    });
  };

  return (
    <Screen
      bar={<AppBar title={parent ? vi.link.moreTitle : vi.link.newTitle} sub={vi.link.newSub} />}
      footer={
        <View style={fs.footRow}>
          <View style={fs.footCancel}>
            <GhostButton title={vi.link.cancel} onPress={() => router.back()} />
          </View>
          <View style={fs.footMain}>
            <Button
              title={vi.link.send}
              onPress={send}
              loading={create.isPending}
              disabled={queued !== null}
            />
          </View>
        </View>
      }
    >
      {banner ? <ErrorBanner title={vi.form.errorTitle} text={banner} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      <Strip text={vi.link.newStrip} />
      {optsError ? (
        <View style={fs.optsError}>
          <ErrorBanner title={vi.link.htx} text={optsError.text} />
          <GhostButton
            small
            title={optsError.action === 'terms' ? vi.home.termsAction : vi.common.retry}
            onPress={() =>
              optsError.action === 'terms' ? router.push('/DieuKhoan') : void opts.refetch()
            }
          />
        </View>
      ) : null}
      <Card>
        <SelectField
          label={vi.link.htx}
          required
          placeholder={vi.link.htxPlaceholder}
          value={f.ownerHtxId}
          options={htxOptions}
          onChange={(v) => set({ ownerHtxId: v })}
          disabled={!!parent}
          error={errors.ownerHtxId}
        />
        <View style={fs.field}>
          <FieldLabel text={vi.link.dataTypes} required />
          <MultiChips<LinkDataType>
            options={types.map((t) => ({ value: t, label: vi.link.dataType[t] }))}
            value={f.dataTypes}
            onToggle={(t) => set({ dataTypes: toggleType(ENUMS.linkDataType, f.dataTypes, t) })}
          />
          <FieldError text={errors.dataTypes} />
        </View>
        <View style={fs.field}>
          <FieldLabel text={vi.link.duration} />
          {parent ? (
            <GreyStrip text={vi.link.months[parent.months] ?? ''} />
          ) : (
            <Chips<string>
              options={MONTHS.map((m) => ({ value: String(m), label: vi.link.months[m] ?? '' }))}
              value={f.months ? String(f.months) : null}
              onChange={(v) => set({ months: Number(v) as LinkMonths })}
            />
          )}
          <FieldError text={errors.months} />
        </View>
        <TextField
          label={vi.link.reason}
          multiline
          placeholder={vi.link.reasonPlaceholder}
          value={f.reason}
          onChangeText={(v) => set({ reason: v })}
          error={errors.reason}
        />
      </Card>
    </Screen>
  );
}

const fs = StyleSheet.create({
  field: { gap: 6 },
  optsError: { gap: space[2] },
  footRow: { flexDirection: 'row', gap: space[3] },
  footCancel: { width: 96 },
  footMain: { flex: 1 },
});
