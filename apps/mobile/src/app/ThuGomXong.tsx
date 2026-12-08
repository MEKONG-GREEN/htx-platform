import { router, useLocalSearchParams } from 'expo-router';
import { formatNumber, vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useCollection } from '@/hooks/useSales';
import { dm, dmy, todayVn } from '@/logic/production';

/** Tạo phiếu thu gom xong (ThuGomXong, FN-23 B2–B3). */
export default function ThuGomXong() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useCollection(id);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const t = q.data;
  return (
    <DoneView
      bar={vi.collection.doneBar}
      title={vi.collection.doneTitle(t.code)}
      sub={vi.collection.doneSub(t.staffName, dmy(todayVn()))}
      rows={[
        [
          vi.collection.doneExpected,
          vi.collection.doneExpectedValue(
            formatNumber(t.expectedRolls),
            t.forecastTon ? formatNumber(t.forecastTon) : null,
          ),
        ],
        [vi.collection.doneAppointment, dmy(t.appointmentOn)],
        [vi.collection.doneVehicle, vi.collection.vehicleLabel[t.vehicle]],
      ]}
      next={[
        vi.collection.nextNotify,
        vi.collection.nextOpen(dm(t.appointmentOn)),
        vi.collection.nextReview,
      ]}
      primary={{ title: vi.collection.toList, onPress: () => router.replace('/DSThuGom') }}
      secondary={{
        title: vi.collection.weighNow,
        onPress: () => router.replace({ pathname: '/PhieuThuGom', params: { id: t.id } }),
      }}
    />
  );
}
