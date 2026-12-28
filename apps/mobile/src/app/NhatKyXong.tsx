import { router, useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { usePlan } from '@/hooks/useProduction';
import { dmy, seasonName } from '@/logic/production';

/** Màn xác nhận xong (FN-15 B5): số bước, tiến độ, việc tiếp theo. Không trừ kho (G4-04). */
export default function NhatKyXong() {
  const { planId, n, doneOn } = useLocalSearchParams<{
    planId: string;
    n: string;
    doneOn: string;
  }>();
  const q = usePlan(planId);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const p = q.data.plan;
  const next = q.data.nextStep;
  const name = vi.plan.planRow(p.cropName, p.varietyName);
  return (
    <DoneView
      bar={vi.diary.doneBar}
      title={vi.diary.doneTitle(Number(n) || 0)}
      sub={vi.diary.doneSub(
        name,
        seasonName(p.seasonKind, p.seasonYear),
        doneOn ? dmy(doneOn) : '',
      )}
      rows={[[vi.diary.kvProgress, vi.diary.progressKv(p.doneCount, p.stepCount)]]}
      next={[
        ...vi.diary.nextSteps,
        ...(next ? [vi.diary.nextWork(next.name, dmy(next.dueOn))] : []),
      ]}
      primary={{ title: vi.diary.backSteps(name), onPress: () => router.back() }}
      secondary={{
        title: vi.diary.backSeason,
        onPress: () => router.replace({ pathname: '/NKCay', params: { seasonId: p.seasonId } }),
      }}
    />
  );
}
