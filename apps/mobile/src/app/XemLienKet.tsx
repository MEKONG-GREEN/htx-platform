import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Linking, Pressable, StyleSheet, Text, View } from 'react-native';
import type { Link, LinkDataType, LinkView } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TabButton, TabStrip } from '@/components/charts';
import { Icon } from '@/components/icons';
import {
  AppBar,
  Empty,
  GhostButton,
  LoadError,
  Loading,
  Screen,
  Strip,
  cardShadow,
  fonts,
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
        <>
          <AppBar
            title={l.owner.name}
            sub={l.endsOn ? vi.link.viewSub(dmy(l.endsOn)) : undefined}
          />
          {l.dataTypes.length > 0 ? (
            <TabStrip>
              {l.dataTypes.map((t) => (
                <TabButton
                  key={t}
                  title={vi.link.dataTypeShort[t]}
                  on={t === type}
                  onPress={() => setType(t)}
                />
              ))}
            </TabStrip>
          ) : null}
        </>
      }
      footer={
        <View style={xs.foot}>
          <View style={xs.half}>
            <GhostButton
              title={vi.link.viewDetail}
              onPress={() => router.push({ pathname: '/DuyetLienKet', params: { id: l.id } })}
            />
          </View>
          {more ? (
            <View style={xs.half}>
              <Button
                title={vi.link.requestMore}
                onPress={() => router.push({ pathname: '/TaoLienKet', params: { parentId: l.id } })}
              />
            </View>
          ) : null}
        </View>
      }
    >
      <View style={xs.ro}>
        <Icon name="lock" size={18} strokeWidth={2} color={color.secondary} />
        <Text style={xs.roText}>{vi.link.viewLock(l.owner.name)}</Text>
      </View>
      {l.pendingExtra ? (
        <Strip text={vi.link.pendingMore(typesText(l.pendingExtra.dataTypes))} />
      ) : null}
      {view.isPending ? <Loading /> : null}
      {view.isError ? <LoadError onRetry={() => void view.refetch()} /> : null}
      {view.data ? <Table data={view.data} owner={l.owner.name} mine={l.viewer.name} /> : null}
      <Text style={xs.note}>{vi.link.viewNote}</Text>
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
      <View style={xs.panel}>
        <View style={xs.cmp}>
          <Text style={[xs.h, xs.label]}>{head}</Text>
          <Text style={[xs.h, xs.col]} numberOfLines={2}>
            {short(owner)}
          </Text>
          <Text style={[xs.h, xs.col]} numberOfLines={2}>
            {short(mine)}
          </Text>
        </View>
        {data.rows.length === 0 ? <Empty text={vi.link.viewEmpty} /> : null}
        {data.rows.map((r, i) => (
          <View key={`${r.metric}-${r.label ?? ''}-${r.unit ?? ''}-${i}`} style={[xs.cmp, xs.line]}>
            <Text style={[xs.cell, xs.label]}>{rowLabel(r)}</Text>
            <Text style={[xs.val, xs.col]}>{formatValue(r.owner, r.kind, r.unit)}</Text>
            <Text style={[xs.val, xs.col]}>{formatValue(r.mine, r.kind, r.unit)}</Text>
          </View>
        ))}
      </View>
      {data.lots.length > 0 ? (
        <View style={[xs.panel, xs.lots]}>
          <Text style={xs.lotsTitle}>{vi.link.lots}</Text>
          {data.lots.map((lot) => (
            <Pressable
              key={lot.code}
              accessibilityRole="link"
              onPress={() => void Linking.openURL(lot.url)}
              style={xs.lot}
            >
              <Text style={xs.lotCode}>{lot.code}</Text>
              <Text style={xs.cellMuted}>
                {vi.link.lotRow(lot.productName, dmy(isoVn(lot.createdAt)))}
              </Text>
            </Pressable>
          ))}
        </View>
      ) : null}
    </>
  );
}

const xs = StyleSheet.create({
  foot: { flexDirection: 'row', gap: space[3] },
  half: { flex: 1 },
  ro: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[2],
    paddingVertical: space[2],
    paddingHorizontal: space[3],
    borderRadius: radius.md,
    backgroundColor: color.secondarySoft,
  },
  roText: {
    flex: 1,
    fontSize: fontSize.caption,
    lineHeight: 18,
    color: color.secondary,
    fontFamily: fonts.regular,
  },
  panel: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    paddingVertical: space[1],
    paddingHorizontal: 14,
    ...cardShadow,
  },
  cmp: { flexDirection: 'row', alignItems: 'center', gap: 6, paddingVertical: space[2] },
  line: { borderTopWidth: 1, borderTopColor: color.divider },
  label: { flex: 1 },
  col: { width: 72, textAlign: 'right' },
  h: {
    fontSize: fontSize.small,
    letterSpacing: 0.4,
    color: color.textMuted,
    fontFamily: fonts.heavy,
  },
  cell: { fontSize: fontSize.caption, color: color.text, fontFamily: fonts.regular },
  val: { fontSize: fontSize.caption, color: color.text, fontFamily: fonts.bold },
  cellMuted: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  note: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  lots: { paddingVertical: space[3], gap: space[2] },
  lotsTitle: { fontSize: 15, color: color.text, fontFamily: fonts.bold },
  lot: { gap: 2, minHeight: size.touchTarget, justifyContent: 'center' },
  lotCode: { fontSize: fontSize.small, color: color.primary, fontFamily: fonts.bold },
});
