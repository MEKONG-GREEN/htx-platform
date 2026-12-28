import { useQuery, useQueryClient } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { ActivityIndicator, Image, Pressable, StyleSheet, Text, View } from 'react-native';
import { formatArea, formatNumber, vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Icon } from '@/components/icons';
import { Badge } from '@/components/production';
import {
  AppBar,
  Card,
  ErrorBanner,
  GhostButton,
  KV,
  LoadError,
  Loading,
  Screen,
  Strip,
  fonts,
} from '@/components/ui';
import { useGps } from '@/hooks/useGps';
import { useHome } from '@/hooks/usePlatform';
import { WaitingBadge } from '@/components/Waiting';
import { useAddPhotoMeta, useStep } from '@/hooks/useProduction';
import { loginErrorText } from '@/logic/auth';
import { canAdjust, canWrite, dmy, isManager, machinesText } from '@/logic/production';
import { queuedFor, takePhoto, uploadPending } from '@/lib/photos';
import { FieldError } from '@/components/listParts';
import { photoTotal } from '@/logic/offlineLists';
import { waitingReason } from '@/logic/photoQueue';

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
  if (q.isLoadingError) return <LoadError error={q.error} onRetry={() => void q.refetch()} />;
  const { plan, step: st, photos } = q.data;
  const write = canWrite(home.data?.modules, 'diary');
  const adjust = canAdjust(plan, write, isManager(home.data));
  const shown = photos.filter((p) => p.url);
  const waiting = (local.data ?? []).filter((l) => !shown.some((p) => p.id === l.id));
  const stuck = waitingReason(waiting);
  const count = photoTotal({
    listed: photos.length,
    shown: shown.length,
    waiting: waiting.length,
    undeclared: waiting.filter((l) => !l.declared).length,
    counted: st.photoCount,
  });
  const shoot = async () => {
    setError(null);
    setBusy(true);
    try {
      const shot = await takePhoto(await gps.get());
      if (shot.status === 'denied') setError(vi.diary.cameraDenied);
      if (shot.status !== 'ok') return;
      await add.mutateAsync({
        stepId: st.id,
        body: shot.input,
        photo: { id: shot.input.id, owner: st.id, uri: shot.uri },
      });
      const uploaded = await uploadPending();
      if (uploaded > 0) await qc.invalidateQueries({ queryKey: ['diary', 'step', id] });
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
  // Bước đã ghi luôn có dòng Máy móc (không dùng máy thì ghi rõ), để biết máy đã được ghi hay chưa.
  if (st.status === 'confirmed' || st.machines.length > 0)
    rows.push([
      vi.diary.kvMachines,
      st.machines.length > 0 ? machinesText(st.machines) : vi.diary.kvNoMachines,
    ]);
  const canShoot = write && plan.status !== 'closed' && count < MAX_PHOTOS;
  const canEdit = st.status === 'confirmed' && adjust && !st.waiting?.locked;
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
        <View style={sx.foot}>
          {canEdit ? (
            <View style={sx.grow}>
              <GhostButton
                title={vi.diary.editContent}
                onPress={() => router.push({ pathname: '/SuaNhatKy', params: { id: st.id } })}
              />
            </View>
          ) : null}
          <View style={sx.grow}>
            <Button title={vi.diary.done} onPress={() => router.back()} />
          </View>
        </View>
      }
    >
      {error ? <ErrorBanner text={error} /> : null}
      {plan.status === 'closed' ? <Strip text={vi.diary.closedNote} /> : null}
      {st.status === 'confirmed' ? (
        <View style={sx.ok}>
          <Icon name="checkCircle" size={22} strokeWidth={2.4} color={color.primary} />
          <Text style={sx.okText}>
            {vi.diary.confirmedBy(st.doneOn ? dmy(st.doneOn) : '', st.confirmedByName ?? '')}
          </Text>
        </View>
      ) : (
        <Badge text={vi.diary.dueOn(dmy(st.dueOn))} tone="neutral" />
      )}
      <WaitingBadge waiting={st.waiting} />
      {st.adjustedAfterClose ? <Badge text={vi.plan.adjusted} tone="warn" /> : null}
      {st.guide ? (
        <Card>
          <Text style={sx.guide}>{st.guide}</Text>
        </Card>
      ) : null}
      {rows.length > 0 ? <KV rows={rows} /> : null}
      {st.deviation && st.note ? (
        <View style={sx.change}>
          <Text style={sx.changeText}>{vi.diary.changeNote(st.note)}</Text>
        </View>
      ) : null}
      <Card style={sx.panel}>
        <View style={sx.panelHead}>
          <Text style={sx.panelTitle}>{vi.diary.attachments}</Text>
          <Text style={sx.muted}>{vi.diary.photos(count)}</Text>
        </View>
        <View style={sx.grid}>
          {shown.map((p) => (
            <Image key={p.id} source={{ uri: p.url }} style={sx.tile} />
          ))}
          {waiting.map((p) => (
            <View key={p.id} style={sx.tile}>
              <Image source={{ uri: p.uri }} style={sx.fill} />
              <View style={sx.waiting}>
                <Text style={sx.waitingText}>{vi.diary.photoWaiting}</Text>
              </View>
            </View>
          ))}
          {canShoot ? (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={vi.diary.takeMore}
              disabled={busy}
              onPress={() => void shoot()}
              style={({ pressed }) => [sx.tile, sx.add, pressed && sx.addPressed]}
            >
              {busy ? (
                <ActivityIndicator color={color.primary} />
              ) : (
                <View style={sx.addInner}>
                  <Icon name="camera" size={22} strokeWidth={2} color={color.primary} />
                  <Text style={sx.addText}>{vi.diary.takeMore}</Text>
                </View>
              )}
            </Pressable>
          ) : null}
        </View>
        {photos.length === 0 && st.photoCount > 0 ? (
          <Text style={sx.muted}>{vi.offline.oldPhotos}</Text>
        ) : null}
        {stuck ? <FieldError text={vi.form.photoNotUploaded(stuck)} /> : null}
        <Text style={sx.muted}>
          {vi.diary.photoAnytime} {vi.diary.photoMax}
        </Text>
      </Card>
    </Screen>
  );
}

const sx = StyleSheet.create({
  foot: { flexDirection: 'row', gap: space[2] },
  grow: { flex: 1 },
  ok: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    paddingVertical: 10,
    paddingHorizontal: space[3],
    borderRadius: radius.md,
    backgroundColor: color.successSoft,
  },
  okText: {
    flex: 1,
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.primaryPressed,
    fontFamily: fonts.bold,
  },
  guide: {
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.textSecondary,
    fontFamily: fonts.regular,
  },
  change: {
    paddingVertical: space[2],
    paddingHorizontal: 10,
    borderRadius: radius.md,
    backgroundColor: color.warningSoft,
  },
  changeText: {
    fontSize: fontSize.caption,
    lineHeight: 18,
    color: color.warning,
    fontFamily: fonts.regular,
  },
  panel: { gap: space[2] },
  panelHead: {
    flexDirection: 'row',
    alignItems: 'baseline',
    justifyContent: 'space-between',
  },
  panelTitle: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  muted: {
    fontSize: fontSize.caption,
    lineHeight: 18,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: space[2] },
  tile: {
    width: '31.5%',
    aspectRatio: 1,
    borderRadius: radius.md,
    overflow: 'hidden',
    backgroundColor: color.neutralSoft,
  },
  fill: { width: '100%', height: '100%' },
  waiting: {
    position: 'absolute',
    left: 0,
    right: 0,
    bottom: 0,
    paddingVertical: 2,
    backgroundColor: color.scrim,
    opacity: 0.75,
  },
  waitingText: {
    fontSize: fontSize.small,
    textAlign: 'center',
    color: color.textOnPrimary,
    fontFamily: fonts.bold,
  },
  add: {
    borderWidth: 1.5,
    borderStyle: 'dashed',
    borderColor: color.primaryBorder,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
  },
  addInner: { alignItems: 'center', justifyContent: 'center', gap: space[1] },
  addPressed: { backgroundColor: color.primarySoft },
  addText: {
    fontSize: fontSize.caption,
    color: color.primary,
    fontFamily: fonts.bold,
    textAlign: 'center',
  },
});
