import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text } from 'react-native';
import type { CollectionVehicle } from '@htx/api-client';
import { ENUMS, formatArea, formatNumber, vi } from '@htx/shared';
import { Button } from '@/components/Button';
import { SelectField } from '@/components/SelectField';
import { TextField } from '@/components/TextField';
import { DateModal } from '@/components/WorkEditor';
import { Chips, s } from '@/components/production';
import {
  AppBar,
  Empty,
  ErrorBanner,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
  Strip,
} from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useCollectionOptions, useCreateCollection } from '@/hooks/useSales';
import { errorCount, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { dmy, todayVn } from '@/logic/production';
import { checkCollection } from '@/logic/sales';

/**
 * Phiếu thu gom rơm (form của DSThuGom; trạng thái lỗi ThuGomLoi, xong ThuGomXong; FN-23 B2): cán bộ HTX có rơm,
 * thửa, số cuộn dự kiến (không vượt dự báo của thửa, BR-03), ngày hẹn, xe.
 */
export default function ThuGom() {
  const home = useHome();
  const opts = useCollectionOptions();
  const create = useCreateCollection();
  const [id] = useState(() => Crypto.randomUUID());
  const [staffId, setStaffId] = useState<string | null>(null);
  const [parcelId, setParcelId] = useState<string | null>(null);
  const [expected, setExpected] = useState('');
  const [appointmentOn, setAppointment] = useState<string | null>(null);
  const [vehicle, setVehicle] = useState<CollectionVehicle | null>(null);
  const [pickDate, setPickDate] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState(false);
  if (opts.isPending) return <Loading />;
  if (opts.isError) return <LoadError onRetry={() => void opts.refetch()} />;
  const parcels = opts.data.parcels;
  const staff = [...new Map(parcels.map((p) => [p.staffId, p.staffName])).entries()];
  const mine = parcels.filter((p) => p.staffId === staffId);
  const parcel = parcels.find((p) => p.parcelId === parcelId);

  const save = () => {
    const f = { parcelId, expectedRolls: expected, appointmentOn, vehicle };
    const e = checkCollection(f, parcels);
    if (!staffId) e.staffId = vi.collection.err.staff;
    setErrors(e);
    setBanner(errorCount(e) > 0 ? vi.form.errorCountSave(errorCount(e)) : null);
    if (errorCount(e) > 0 || !parcel || !appointmentOn || !vehicle) return;
    create.mutate(
      {
        id,
        parcelId: parcel.parcelId,
        planId: parcel.planId,
        expectedRolls: Number(expected.trim()),
        appointmentOn,
        vehicle,
      },
      {
        onError: (err) => {
          const fe = fieldErrors(err);
          setErrors(fe);
          setBanner(
            errorCount(fe) > 0 ? vi.form.errorCountSave(errorCount(fe)) : loginErrorText(err),
          );
        },
        onSuccess: (r) => {
          if (r.status === 'queued') setQueued(true);
          else router.replace({ pathname: '/ThuGomXong', params: { id } });
        },
      },
    );
  };

  return (
    <Screen
      bar={<AppBar title={vi.collection.formTitle} sub={home.data?.htxName} />}
      footer={
        <Button
          title={vi.collection.save}
          onPress={save}
          loading={create.isPending}
          disabled={queued || parcels.length === 0}
        />
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
      {opts.data.strawReady ? null : <Strip text={vi.collection.strawNotReady} />}
      {parcels.length === 0 ? <Empty text={vi.collection.noParcels} /> : null}
      <SelectField
        label={vi.collection.staff}
        required
        value={staffId}
        options={staff.map(([v, label]) => ({ value: v, label }))}
        onChange={(v) => {
          setStaffId(v);
          const own = parcels.filter((p) => p.staffId === v);
          setParcelId(own.length === 1 && own[0] ? own[0].parcelId : null);
        }}
        error={errors.staffId}
      />
      <SelectField
        label={vi.collection.parcel}
        required
        disabled={!staffId}
        value={parcelId}
        options={mine.map((p) => ({
          value: p.parcelId,
          label: vi.collection.parcelOption(p.parcelName, formatArea(p.areaHa)),
        }))}
        onChange={setParcelId}
        error={errors.parcelId}
      />
      <TextField
        label={vi.collection.expected}
        required
        keyboardType="number-pad"
        value={expected}
        onChangeText={setExpected}
        hint={
          parcel?.forecastRolls !== undefined
            ? vi.collection.forecastHint(
                formatNumber(parcel.forecastRolls),
                formatArea(parcel.areaHa),
              )
            : undefined
        }
        error={errors.expectedRolls}
        right={<Text style={s.muted}>{vi.collection.rollUnit}</Text>}
      />
      <SectionLabel text={vi.collection.appointment} />
      <Pressable accessibilityRole="button" onPress={() => setPickDate(true)} style={s.item}>
        <Text style={s.strong}>{appointmentOn ? dmy(appointmentOn) : vi.admin.choose}</Text>
      </Pressable>
      {errors.appointmentOn ? (
        <ErrorBanner title={vi.collection.appointment} text={errors.appointmentOn} />
      ) : null}
      <SectionLabel text={vi.collection.vehicle} />
      <Chips<CollectionVehicle>
        options={ENUMS.collectionVehicle.map((v) => ({
          value: v,
          label: vi.collection.vehicleLabel[v],
        }))}
        value={vehicle}
        onChange={setVehicle}
      />
      {errors.vehicle ? <ErrorBanner title={vi.collection.vehicle} text={errors.vehicle} /> : null}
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
