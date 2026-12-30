import { router, useLocalSearchParams } from 'expo-router';
import { Alert, View } from 'react-native';
import { formatDateTime, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { CompareTable, FieldList } from '@/components/Review';
import { MutedNote } from '@/components/listParts';
import { AppBar, Empty, ErrorBanner, GhostButton, Loading, Screen, Strip } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useMineFields, useResolveReview, useReviewItem, useServerRecord } from '@/hooks/useReview';
import { loginErrorText } from '@/logic/auth';
import { isOffline } from '@/logic/offlineRead';
import { canWrite, isManager } from '@/logic/production';
import {
  compareFields,
  editTarget,
  isEditable,
  mineAction,
  openTarget,
  reviewChange,
  reviewTitle,
  serverByText,
  serverFields,
  type ReviewItem,
  type ServerRecord,
} from '@/logic/review';

/** Một mục cần xem lại: bản trên máy cạnh bản máy chủ, chọn dùng bản máy chủ hoặc sửa lại từ bản đó. */
export default function XemLaiMuc() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const { item, isPending } = useReviewItem(id);
  if (isPending) return <Loading />;
  if (item) return <ReviewDetail item={item} />;
  return (
    <Screen bar={<AppBar title={vi.review.title} />}>
      <Empty text={vi.review.resolved} />
    </Screen>
  );
}

function ReviewDetail({ item }: { item: ReviewItem }) {
  const server = useServerRecord(item);
  const record = server.isError ? undefined : server.data;
  return (
    <Screen
      bar={<AppBar title={reviewTitle(item)} sub={serverByText(item.conflict)} />}
      footer={<Actions item={item} record={server.isFetching ? undefined : record} />}
    >
      <MutedNote text={vi.review.enteredAt(formatDateTime(item.createdAt))} />
      {server.isError ? (
        <>
          <ErrorBanner text={serverErrorText(server.error)} />
          <GhostButton title={vi.review.reload} onPress={() => void server.refetch()} />
        </>
      ) : null}
      <Content item={item} record={record} />
      {server.isPending ? <Loading /> : null}
    </Screen>
  );
}

const serverErrorText = (err: unknown): string =>
  err instanceof Error && err.message === vi.review.unknownPlan
    ? err.message
    : isOffline(err)
      ? vi.review.needsNetwork
      : loginErrorText(err);

/** Kế hoạch, tên vật tư và máy có sẵn trong bản máy chủ. */
function knownNames(r: ServerRecord | undefined) {
  if (r?.kind === 'batch') return { plan: r.plan, machines: r.batch.machines };
  if (r?.kind !== 'step') return {};
  const { plan, step } = r.detail;
  return { plan, materials: step.materials, machines: step.machines };
}

function Content({ item, record }: { item: ReviewItem; record: ServerRecord | undefined }) {
  const mine = useMineFields(item, knownNames(record));
  const change = reviewChange(item);
  const action = change ? mineAction(change) : null;
  const theirs = record ? serverFields(record) : null;
  const rows = theirs && !action ? compareFields(mine, theirs) : null;
  return (
    <>
      {action ? <Strip text={vi.review.myAction(action)} /> : null}
      {rows ? <CompareTable rows={rows} /> : null}
      {rows?.every((r) => !r.differs) ? <Strip text={vi.review.same} /> : null}
      {!rows && mine.length > 0 ? <FieldList title={vi.review.mine} fields={mine} /> : null}
      {theirs && action ? <FieldList title={vi.review.server} fields={theirs} /> : null}
      {record && !theirs ? (
        <Strip text={record.kind === 'gone' ? vi.review.serverGone : vi.review.serverPending} />
      ) : null}
    </>
  );
}

function Actions({ item, record }: { item: ReviewItem; record: ServerRecord | undefined }) {
  const home = useHome();
  const resolve = useResolveReview(() => router.back());
  const change = reviewChange(item);
  const open = change ? openTarget(change) : null;
  const target = record
    ? editTarget(item.id, record, {
        write: canWrite(home.data?.modules, 'diary'),
        manager: isManager(home.data),
      })
    : null;
  const askUseServer = () =>
    Alert.alert(
      vi.review.useServerTitle,
      [...(record ? [] : [vi.review.notSeen]), vi.review.useServerBody].join('\n\n'),
      [
        { text: vi.common.cancel, style: 'cancel' },
        {
          text: vi.review.useServer,
          style: 'destructive',
          onPress: () => resolve.mutate(item.id),
        },
      ],
    );
  return (
    <View style={{ gap: space[2] }}>
      {resolve.error ? <ErrorBanner text={loginErrorText(resolve.error)} /> : null}
      {open ? <MutedNote text={vi.review.noEdit} /> : null}
      {record && isEditable(record) && !target && home.data ? (
        <MutedNote text={vi.review.noRight} />
      ) : null}
      <Button title={vi.review.useServer} loading={resolve.isPending} onPress={askUseServer} />
      {target ? (
        // Thay màn này: lưu xong hay thoát giữa chừng đều quay về danh sách.
        <GhostButton title={vi.review.edit} onPress={() => router.replace(target)} />
      ) : null}
      {open ? (
        <GhostButton
          title={open.pathname === '/CanMau' ? vi.review.openBatch : vi.review.openTicket}
          onPress={() => router.push(open)}
        />
      ) : null}
    </View>
  );
}
