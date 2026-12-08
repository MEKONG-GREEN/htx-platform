import { useQuery, useQueryClient } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Image, Text, View } from 'react-native';
import { formatArea, formatNumber, vi } from '@htx/shared';
import { radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Badge, s } from '@/components/production';
import {
  AppBar,
  Card,
  ErrorBanner,
  GhostButton,
  KV,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
  Strip,
} from '@/components/ui';
import { useGps } from '@/hooks/useGps';
import { useHome } from '@/hooks/usePlatform';
import { htx, useAddPhotoMeta, useStep } from '@/hooks/useProduction';
import { loginErrorText } from '@/logic/auth';
import { canAdjust, canWrite, dmy, isManager, machinesText } from '@/logic/production';
import { queuedFor, queueUpload, takePhoto, uploadPending } from '@/lib/photos';

const MAX_PHOTOS = 5;

/** Chi tiết việc nhật ký (FN-15 B6, BR-06): nội dung đã làm, ảnh đính kèm, Chụp thêm (tối đa 5 ảnh/bước). */
export default function NKChiTiet() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useStep(id);
  const home = useHome();
  const gps = useGps();
  const qc = useQueryClient();
  const add = useAddPhotoMeta();
  const local = useQuery({ queryKey: ['photo-queue', id], queryFn: () => queuedFor(id) });
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const { plan, step: st, photos } = q.data;
  const write = canWrite(home.data?.modules, 'diary');
  const adjust = canAdjust(plan, write, isManager(home.data));
  const shown = photos.filter((p) => p.url);
  const waiting = (local.data ?? []).filter((l) => !shown.some((p) => p.id === l.id));
  const count = Math.max(photos.length, shown.length + waiting.length);
  const shoot = async () => {
    setError(null);
    setBusy(true);
    try {
      const shot = await takePhoto(await gps.get());
      if (shot.status === 'denied') setError(vi.diary.cameraDenied);
      if (shot.status !== 'ok') return;
      await add.mutateAsync({ stepId: st.id, body: shot.input });
      await queueUpload(htx(), st.id, shot.input.id, shot.uri);
      await qc.invalidateQueries({ queryKey: ['photo-queue', id] });
      if ((await uploadPending()) > 0)
        await qc.invalidateQueries({ queryKey: ['diary', 'step', id] });
    } catch (e) {
      setError(loginErrorText(e));
    } finally {
      setBusy(false);
    }
  };
  const rows: [string, string][] = [];
  if (st.doneOn) rows.push([vi.diary.kvDoneOn, dmy(st.doneOn)]);
  if (st.areaHa) rows.push([vi.diary.kvArea, formatArea(st.areaHa)]);
  if (st.materials.length > 0)
    rows.push([
      vi.diary.kvMaterials,
      st.materials.map((m) => `${m.materialName ?? ''} ${formatNumber(m.qty)}`).join(', '),
    ]);
  if (st.machines.length > 0) rows.push([vi.diary.kvMachines, machinesText(st.machines)]);
  return (
    <Screen
      bar={
        <AppBar
          title={st.name}
          sub={vi.diary.editSub(
            st.stageName,
            vi.plan.planRow(plan.cropName, plan.varietyName),
            st.position,
          )}
        />
      }
      footer={
        <View style={{ gap: space[2] }}>
          {write && plan.status !== 'closed' && count < MAX_PHOTOS ? (
            <Button title={vi.diary.takeMore} onPress={() => void shoot()} loading={busy} />
          ) : null}
          {st.status === 'confirmed' && adjust ? (
            <GhostButton
              title={vi.diary.editContent}
              onPress={() => router.push({ pathname: '/SuaNhatKy', params: { id: st.id } })}
            />
          ) : null}
        </View>
      }
    >
      {error ? <ErrorBanner text={error} /> : null}
      {plan.status === 'closed' ? <Strip text={vi.diary.closedNote} /> : null}
      {st.status === 'confirmed' ? (
        <Strip
          text={vi.diary.confirmedBy(st.doneOn ? dmy(st.doneOn) : '', st.confirmedByName ?? '')}
        />
      ) : (
        <Badge text={vi.diary.dueOn(dmy(st.dueOn))} tone="neutral" />
      )}
      {st.adjustedAfterClose ? <Badge text={vi.plan.adjusted} tone="warn" /> : null}
      {st.guide ? (
        <Card>
          <Text style={s.muted}>{st.guide}</Text>
        </Card>
      ) : null}
      {rows.length > 0 ? <KV rows={rows} /> : null}
      {st.deviation && st.note ? <Strip text={vi.diary.changeNote(st.note)} /> : null}
      <SectionLabel text={`${vi.diary.attachments} · ${vi.diary.photos(count)}`} />
      <Text style={s.muted}>
        {vi.diary.photoAnytime} {vi.diary.photoMax}
      </Text>
      <View style={[s.row, { flexWrap: 'wrap' }]}>
        {shown.map((p) => (
          <Image
            key={p.id}
            source={{ uri: p.url }}
            style={{ width: 96, height: 96, borderRadius: radius.sm }}
          />
        ))}
        {waiting.map((p) => (
          <View key={p.id} style={{ gap: 2 }}>
            <Image
              source={{ uri: p.uri }}
              style={{ width: 96, height: 96, borderRadius: radius.sm }}
            />
            <Text style={s.muted}>{vi.diary.photoWaiting}</Text>
          </View>
        ))}
      </View>
    </Screen>
  );
}
