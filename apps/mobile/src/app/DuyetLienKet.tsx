import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Alert, StyleSheet, View } from 'react-native';
import type { Link, LinkDataType, LinkMonths } from '@htx/api-client';
import { linkRefusedTypes, linkShownTypes, planLinkDecision, vi } from '@htx/shared';
import { Button } from '@/components/Button';
import { LinkTypeChoices } from '@/components/LinkTypeChoices';
import { FieldError, FieldLabel, GreyStrip } from '@/components/listParts';
import { Badge, Chips } from '@/components/production';
import { AppBar, Card, ErrorBanner, KV, LoadError, Loading, Screen, Strip } from '@/components/ui';
import { useDecideLink, useLink } from '@/hooks/useLink';
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { linkBadge, otherHtx, typesText } from '@/logic/link';
import { dm, dmy } from '@/logic/production';
import { isoVn } from '@/logic/task';
import { queuedText, type QueuedReason } from '@/logic/outbox';

const MONTHS: LinkMonths[] = [3, 6, 12];

/**
 * Duyệt yêu cầu liên kết (DuyetLienKet, FN-26 B4): Quản lý HTX được xin xem chọn Cho xem hoặc Không cho từng loại
 * (G7-14), giữ hoặc đổi thời hạn (G7-13). Một nút gửi: còn loại cho xem thì các loại đó đi tiếp lên Admin, không cho
 * loại nào mới từ chối cả yêu cầu. Liên kết không chờ mình duyệt thì màn chỉ xem chi tiết.
 */
export default function DuyetLienKet() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useLink(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  return <Decide link={q.data} />;
}

function Decide({ link: l }: { link: Link }) {
  const decide = useDecideLink();
  const [types, setTypes] = useState<LinkDataType[]>(l.requestedTypes);
  const [months, setMonths] = useState<LinkMonths>(l.months);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  const open = l.actions.decide;
  const other = otherHtx(l);
  const badge = linkBadge(l);
  const refused = linkRefusedTypes(l);
  const plan = planLinkDecision(l.requestedTypes, types);

  const send = () => {
    setErrors({});
    setBanner(null);
    decide.mutate(
      {
        id: l.id,
        body:
          plan.decision === 'approve'
            ? { decision: 'approve', dataTypes: plan.allowed, months }
            : { decision: 'reject' },
      },
      {
        onError: (err) => {
          const fe = fieldErrors(err);
          setErrors(fe);
          setBanner(errorCount(fe) > 0 ? errorListText(fe) : loginErrorText(err));
        },
        onSuccess: (r) => {
          if (r.status === 'queued') setQueued(r.reason);
          else router.replace('/DSLienKet');
        },
      },
    );
  };

  /** Từ chối cả yêu cầu không làm lại được nên hỏi lại một lần (G7-34). */
  const submit = () => {
    if (plan.decision === 'approve') return send();
    Alert.alert(vi.link.rejectAll, vi.link.rejectNote(l.viewer.name), [
      { text: vi.link.cancel, style: 'cancel' },
      { text: vi.link.rejectAll, style: 'destructive', onPress: send },
    ]);
  };

  const rows: [string, string][] = [];
  rows.push([vi.link.htx, vi.link.htxOption(other.name, other.provinceName)]);
  if (!open) {
    rows.push([vi.link.dataTypes, typesText(linkShownTypes(l))]);
    if (refused.length > 0) rows.push([vi.link.refused, typesText(refused)]);
    rows.push([
      vi.link.duration,
      l.endsOn ? vi.link.until(dmy(l.endsOn)) : (vi.link.months[l.months] ?? ''),
    ]);
  }
  if (l.requestedByName) rows.push([vi.link.askedBy, l.requestedByName]);
  if (l.reason) rows.push([vi.link.reason, l.reason]);

  return (
    <Screen
      bar={
        <AppBar
          title={open ? vi.link.decideTitle : vi.link.detailTitle}
          right={<Badge text={badge.text} tone={badge.tone} />}
        />
      }
      footer={
        open ? (
          <Button
            title={vi.link.decideButton(plan.allowed.length, plan.refused.length)}
            onPress={submit}
            loading={decide.isPending}
            disabled={queued !== null}
          />
        ) : undefined
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      {open ? (
        <GreyStrip text={vi.link.decideStrip(l.viewer.name, dm(isoVn(l.requestedAt)))} />
      ) : !l.outgoing ? (
        <Strip text={vi.link.sharedWith(l.viewer.name)} />
      ) : null}
      {l.rejectReason ? <Strip text={vi.link.rejectReason(l.rejectReason)} /> : null}
      {l.pendingExtra ? (
        <Strip text={vi.link.pendingMore(typesText(l.pendingExtra.dataTypes))} />
      ) : null}
      <KV rows={rows} />
      {open ? (
        <>
          <Card>
            <View style={ds.field}>
              <FieldLabel text={vi.link.dataTypes} required />
              <LinkTypeChoices options={l.requestedTypes} allowed={types} onChange={setTypes} />
              <FieldError text={errors.dataTypes} />
            </View>
            {l.parentId || plan.decision === 'reject' ? null : (
              <View style={ds.field}>
                <FieldLabel text={vi.link.duration} />
                <Chips<string>
                  options={MONTHS.map((m) => ({
                    value: String(m),
                    label: vi.link.months[m] ?? '',
                  }))}
                  value={String(months)}
                  onChange={(v) => setMonths(Number(v) as LinkMonths)}
                />
              </View>
            )}
          </Card>
        </>
      ) : null}
    </Screen>
  );
}

const ds = StyleSheet.create({
  field: { gap: 6 },
});
