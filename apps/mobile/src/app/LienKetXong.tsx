import { router, useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import { DoneView, LoadError, Loading } from '@/components/ui';
import { useLink } from '@/hooks/useLink';

/** Gửi yêu cầu liên kết xong (LienKetXong, FN-26 B3): chờ HTX kia đồng ý rồi Admin duyệt. */
export default function LienKetXong() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useLink(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const l = q.data;
  const htx = l.owner.name;
  return (
    <DoneView
      bar={vi.link.doneBar}
      title={vi.link.doneTitle(htx)}
      sub={vi.link.doneSub(htx)}
      rows={[
        [vi.link.doneData, l.requestedTypes.map((t) => vi.link.dataType[t]).join(', ')],
        [vi.link.doneDuration, vi.link.months[l.months] ?? ''],
      ]}
      next={[vi.link.next1(htx), vi.link.next2, vi.link.next3]}
      primary={{ title: vi.link.toList, onPress: () => router.replace('/DSLienKet') }}
      secondary={{ title: vi.link.toHome, onPress: () => router.replace('/TrangChu') }}
    />
  );
}
