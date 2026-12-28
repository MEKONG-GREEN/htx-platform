import * as Crypto from 'expo-crypto';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import type { CollectionVehicle } from '@htx/api-client';
import { ENUMS, formatArea, formatNumber, vi } from '@htx/shared';
import { CancelSaveFooter, Field, FieldBox, Unit } from '@/components/listParts';
import { SelectField } from '@/components/SelectField';
import { TextField } from '@/components/TextField';
import { DateModal } from '@/components/WorkEditor';
import { Chips } from '@/components/production';
import {
  AppBar,
  Card,
  Empty,
  ErrorBanner,
  LoadError,
  Loading,
  Screen,
  Strip,
} from '@/components/ui';
import { useRedo } from '@/hooks/useFailed';
import { useHome } from '@/hooks/usePlatform';
import { useCollectionOptions, useCreateCollection } from '@/hooks/useSales';
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { redoChange } from '@/logic/failedOps';
import { dmy, seasonName, todayVn } from '@/logic/production';
import { checkCollection } from '@/logic/sales';
import type { OutboxItem } from '@/lib/outbox';

/**
 * Phiếu thu gom rơm (form của DSThuGom; trạng thái lỗi ThuGomLoi, xong ThuGomXong; FN-23 B2): chọn kế hoạch rồi
 * thành viên tham gia kế hoạch đó, số cuộn dự kiến (không vượt dự báo theo diện tích của thành viên, BR-03), ngày hẹn, xe.
 */
export default function ThuGom() {
  const { redo } = useLocalSearchParams<{ redo?: string }>();
  const { op, ready } = useRedo(redo);
  return ready ? <CollectionForm redo={op} /> : <Loading />;
}

/** `redo`: phiếu bị máy chủ từ chối, mở lại với nội dung đã nhập. */
function CollectionForm({ redo }: { redo: OutboxItem | undefined }) {
  const before = redoChange(redo, 'ticketNew')?.body;
  const home = useHome();
  const opts = useCollectionOptions();
  const create = useCreateCollection();
  const [id] = useState(() => before?.id ?? Crypto.randomUUID());
  const [planId, setPlanId] = useState<string | null>(before?.planId ?? null);
  const [staffId, setStaffId] = useState<string | null>(before?.staffId ?? null);
  const [expected, setExpected] = useState(before ? String(before.expectedRolls) : '');
  const [appointmentOn, setAppointment] = useState<string | null>(before?.appointmentOn ?? null);
  const [vehicle, setVehicle] = useState<CollectionVehicle | null>(before?.vehicle ?? null);
  const [pickDate, setPickDate] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(
    redo?.lastError ? vi.failedOps.reason(redo.lastError) : null,
  );
  if (opts.isPending) return <Loading />;
  if (opts.isLoadingError)
    return <LoadError error={opts.error} onRetry={() => void opts.refetch()} />;
  const members = opts.data.members;
  const plans = [
    ...new Map(
      members.map((m) => [m.planId, `${seasonName(m.seasonKind, m.seasonYear)} · ${m.planName}`]),
    ).entries(),
  ];
  const ofPlan = members.filter((m) => m.planId === planId);
  const member = ofPlan.find((m) => m.staffId === staffId);

  const save = () => {
    const f = { planId, staffId, expectedRolls: expected, appointmentOn, vehicle };
    const e = checkCollection(f, members);
    setErrors(e);
    setBanner(errorCount(e) > 0 ? vi.form.errorCountSave(errorCount(e)) : null);
    if (errorCount(e) > 0 || !member || !appointmentOn || !vehicle) return;
    create.mutate(
      {
        body: {
          id,
          staffId: member.staffId,
          planId: member.planId,
          expectedRolls: Number(expected.trim()),
          appointmentOn,
          vehicle,
        },
        replaces: redo?.id,
      },
      {
        onError: (err) => {
          const fe = fieldErrors(err);
          setErrors(fe);
          setBanner(errorCount(fe) > 0 ? errorListText(fe) : loginErrorText(err));
        },
        onSuccess: (r) => {
          // Phiếu đã hiện "Chờ gửi" trong danh sách thu gom.
          if (r.status === 'queued') router.back();
          else router.replace({ pathname: '/ThuGomXong', params: { id } });
        },
      },
    );
  };

  return (
    <Screen
      bar={<AppBar title={vi.collection.formTitle} sub={home.data?.htxName} />}
      footer={
        <CancelSaveFooter
          onCancel={() => router.back()}
          title={vi.collection.save}
          onPress={save}
          loading={create.isPending}
          disabled={members.length === 0}
        />
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {opts.data.strawReady ? null : <Strip text={vi.collection.strawNotReady} />}
      {members.length === 0 ? <Empty text={vi.collection.noMembers} /> : null}
      <Card>
        <SelectField
          label={vi.collection.plan}
          required
          searchable
          value={planId}
          options={plans.map(([v, label]) => ({ value: v, label }))}
          onChange={(v) => {
            setPlanId(v);
            const own = members.filter((m) => m.planId === v);
            setStaffId(own.length === 1 && own[0] ? own[0].staffId : null);
          }}
          error={errors.planId}
        />
        <SelectField
          label={vi.collection.staff}
          required
          searchable
          disabled={!planId}
          value={staffId}
          options={ofPlan.map((m) => ({
            value: m.staffId,
            label: vi.collection.memberOption(m.staffName, formatArea(m.areaHa)),
          }))}
          onChange={setStaffId}
          error={errors.staffId}
        />
        <TextField
          label={vi.collection.expected}
          required
          keyboardType="number-pad"
          value={expected}
          onChangeText={setExpected}
          hint={
            member?.forecastRolls !== undefined
              ? vi.collection.forecastHint(
                  formatNumber(member.forecastRolls),
                  formatArea(member.areaHa),
                )
              : undefined
          }
          error={errors.expectedRolls}
          right={<Unit text={vi.collection.rollUnit} />}
        />
        <FieldBox
          label={vi.collection.appointment}
          required
          value={appointmentOn ? dmy(appointmentOn) : null}
          error={errors.appointmentOn}
          onPress={() => setPickDate(true)}
        />
        <Field label={vi.collection.vehicle} required error={errors.vehicle}>
          <Chips<CollectionVehicle>
            options={ENUMS.collectionVehicle.map((v) => ({
              value: v,
              label: vi.collection.vehicleLabel[v],
            }))}
            value={vehicle}
            onChange={setVehicle}
          />
        </Field>
      </Card>
      <DateModal
        visible={pickDate}
        title={vi.collection.appointment}
        value={appointmentOn ?? todayVn()}
        onClose={() => setPickDate(false)}
        onPick={setAppointment}
      />
    </Screen>
  );
}
