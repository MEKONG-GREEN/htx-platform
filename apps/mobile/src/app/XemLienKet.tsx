import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Linking, Pressable, Text, View } from 'react-native';
import type { Link, LinkDataType, LinkView } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Chips, s } from '@/components/production';
import {
  AppBar,
  Card,
  Empty,
  GhostButton,
  LoadError,
  Loading,
  Screen,
  Strip,
} from '@/components/ui';
import { useLink, useLinkView } from '@/hooks/useLink';
import { useHome } from '@/hooks/usePlatform';
import { formatValue, rowLabel, typesText } from '@/logic/link';
import { dmy, isManager, seasonName } from '@/logic/production';
import { isoVn } from '@/logic/task';

/**
 * Xem dữ liệu HTX liên kết (XemLienKet, FN-26 B5): chỉ tab của loại đã duyệt (AC-02), bảng so sánh HTX kia với HTX
 * mình theo mùa đang chạy (G7-12), chỉ xem. "Xin thêm dữ liệu" mở TaoLienKet cho liên kết này (G7-16).
 */
export default function XemLienKet() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useLink(id);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  return <Compare link={q.data} />;
}

function Compare({ link: l }: { link: Link }) {
  const home = useHome();
  const [type, setType] = useState<LinkDataType | null>(l.dataTypes[0] ?? null);
  const view = useLinkView(l.id, type);
  const more = l.actions.requestMore && isManager(home.data);
  return (
    <Screen
      bar={
        <AppBar title={l.owner.name} sub={l.endsOn ? vi.link.viewSub(dmy(l.endsOn)) : undefined} />
      }
      footer={
        <View style={{ flexDirection: 'row', gap: space[2] }}>
          <View style={{ flex: 1 }}>
            <GhostButton
              title={vi.link.viewDetail}
              onPress={() => router.push({ pathname: '/DuyetLienKet', params: { id: l.id } })}
            />
          </View>
          {more ? (
            <View style={{ flex: 1 }}>
              <Button
                title={vi.link.requestMore}
                onPress={() => router.push({ pathname: '/TaoLienKet', params: { parentId: l.id } })}
              />
            </View>
          ) : null}
        </View>
      }
    >
      <Chips<LinkDataType>
        options={l.dataTypes.map((t) => ({ value: t, label: vi.link.dataTypeShort[t] }))}
        value={type}
        onChange={setType}
      />
      <Strip text={vi.link.viewLock(l.owner.name)} />
      {l.pendingExtra ? (
        <Strip text={vi.link.pendingMore(typesText(l.pendingExtra.dataTypes))} />
      ) : null}
      {view.isPending ? <Loading /> : null}
      {view.isError ? <LoadError onRetry={() => void view.refetch()} /> : null}
      {view.data ? <Table data={view.data} owner={l.owner.name} mine={l.viewer.name} /> : null}
      <Text style={s.muted}>{vi.link.viewNote}</Text>
    </Screen>
  );
}

const short = (name: string) => name.replace(/^HTX\s+/i, '').toUpperCase();

function Table({ data, owner, mine }: { data: LinkView; owner: string; mine: string }) {
  const head = data.season
    ? seasonName(data.season.kind, data.season.year).toUpperCase()
    : vi.link.noSeason;
  return (
    <>
      <Card style={{ gap: 0, paddingVertical: space[1] }}>
        <View style={[s.row, { paddingVertical: space[2], gap: space[2] }]}>
          <Text style={[s.muted, { flex: 2 }]}>{head}</Text>
          <Text style={[s.strong, { flex: 1.3, textAlign: 'right' }]}>{short(owner)}</Text>
          <Text style={[s.strong, { flex: 1.3, textAlign: 'right' }]}>{short(mine)}</Text>
        </View>
        {data.rows.length === 0 ? <Empty text={vi.link.viewEmpty} /> : null}
        {data.rows.map((r, i) => (
          <View
            key={`${r.metric}-${r.label ?? ''}-${r.unit ?? ''}-${i}`}
            style={[
              s.row,
              {
                paddingVertical: space[2],
                gap: space[2],
                borderTopWidth: 1,
                borderTopColor: color.border,
              },
            ]}
          >
            <Text style={[s.muted, { flex: 2 }]}>{rowLabel(r)}</Text>
            <Text style={[s.strong, { flex: 1.3, textAlign: 'right' }]}>
              {formatValue(r.owner, r.kind, r.unit)}
            </Text>
            <Text style={[s.strong, { flex: 1.3, textAlign: 'right' }]}>
              {formatValue(r.mine, r.kind, r.unit)}
            </Text>
          </View>
        ))}
      </Card>
      {data.lots.length > 0 ? (
        <Card style={{ gap: space[2] }}>
          <Text style={s.strong}>{vi.link.lots}</Text>
          {data.lots.map((lot) => (
            <Pressable
              key={lot.code}
              accessibilityRole="link"
              onPress={() => void Linking.openURL(lot.url)}
              style={{ gap: 2 }}
            >
              <Text style={[s.strong, { color: color.primary }]}>{lot.code}</Text>
              <Text style={s.muted}>
                {vi.link.lotRow(lot.productName, dmy(isoVn(lot.createdAt)))}
              </Text>
            </Pressable>
          ))}
        </Card>
      ) : null}
    </>
  );
}
