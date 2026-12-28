import { router, useLocalSearchParams } from 'expo-router';
import * as Crypto from 'expo-crypto';
import { formatArea, vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { usePlan } from '@/hooks/useProduction';
import { planAmount } from '@/logic/livestock';
import { dmy, seasonName } from '@/logic/production';
import { setDraft } from '@/lib/planDraft';

/** Màn lưu xong kế hoạch (FN-14 B5): lịch gieo, quy trình, đất còn trống, nhật ký tạo sẵn N bước. */
export default function KHXong() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = usePlan(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const { plan: p, landFree: f } = q.data;
  return (
    <DoneView
      bar={vi.plan.savedBar}
      title={vi.plan.savedTitle(p.cropName, p.varietyName)}
      sub={vi.plan.savedSub(seasonName(p.seasonKind, p.seasonYear), planAmount(p))}
      rows={[
        [vi.plan.kvVariety, p.varietyName],
        [vi.plan.kvSchedule, `${dmy(p.startsOn)} → ${dmy(p.endsOn)}`],
        [vi.plan.kvProcess, vi.plan.processSteps(p.processCode, p.stepCount)],
        [vi.plan.kvFree, formatArea(f.freeHa)],
      ]}
      next={[vi.plan.nextDiary(p.stepCount), vi.plan.nextMore(formatArea(f.freeHa))]}
      primary={{
        title: vi.plan.addOther,
        onPress: () => {
          setDraft({
            id: Crypto.randomUUID(),
            seasonId: p.seasonId,
            frameFrom: p.startsOn,
            frameTo: p.endsOn,
            kind: 'crop',
            variety: null,
            breed: null,
            members: [],
            startsOn: p.startsOn,
            endsOn: p.endsOn,
            expectedYield: '',
            processId: null,
            copiedFromId: null,
          });
          router.replace('/KHBuoc2');
        },
      }}
      secondary={{
        title: vi.plan.viewSeason,
        onPress: () =>
          router.replace({ pathname: '/TaoVuKeHoach', params: { seasonId: p.seasonId } }),
      }}
    />
  );
}
