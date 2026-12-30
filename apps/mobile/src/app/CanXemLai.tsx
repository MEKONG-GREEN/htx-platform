import { router } from 'expo-router';
import { formatDateTime, vi } from '@htx/shared';
import { ListCard, ListRow } from '@/components/listParts';
import { AppBar, Empty, LoadError, Loading, Screen, Strip } from '@/components/ui';
import { useReviewItems } from '@/hooks/useReview';
import { reviewTitle, serverByText } from '@/logic/review';

/** Các thao tác người khác đã ghi trước trên máy chủ; mở từng mục để so sánh và chọn. */
export default function CanXemLai() {
  const q = useReviewItems();
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError error={q.error} onRetry={() => void q.refetch()} />;
  return (
    <Screen bar={<AppBar title={vi.review.title} />}>
      {q.data.length === 0 ? (
        <Empty text={vi.review.empty} />
      ) : (
        <>
          <Strip text={vi.review.bannerHint} />
          <ListCard>
            {q.data.map((item, i) => (
              <ListRow
                key={item.id}
                first={i === 0}
                title={reviewTitle(item)}
                sub={`${serverByText(item.conflict)}\n${vi.review.enteredAt(formatDateTime(item.createdAt))}`}
                onPress={() => router.push({ pathname: '/XemLaiMuc', params: { id: item.id } })}
              />
            ))}
          </ListCard>
        </>
      )}
    </Screen>
  );
}
