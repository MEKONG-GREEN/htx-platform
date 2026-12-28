import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize } from '@htx/ui-tokens';
import { Legend, Panel } from '@/components/charts';
import { SelectField } from '@/components/SelectField';
import { Check } from '@/components/production';
import {
  AppBar,
  Empty,
  fonts,
  GhostButton,
  LoadError,
  Loading,
  Screen,
  Strip,
} from '@/components/ui';
import { useConsumption, usePlanOptions } from '@/hooks/useInventory';
import { hasNorm, qty } from '@/logic/inventory';
import { seasonName } from '@/logic/production';
import { maxOf, planAmount, share } from '@/logic/report';

const pct = (v: number) => `${Math.round(Math.min(Math.max(v, 0), 1) * 100)}%` as const;

/**
 * Vật tư tiêu thụ của một kế hoạch (FN-17 B5, BR-04, AC-03): mỗi vật tư 3 số tách riêng Định mức / Đã xuất / Ghi trong
 * nhật ký. Mở từ dòng kế hoạch ở BCTieuThu (báo cáo theo vụ có tiền, Diệu chốt 10/12); giữ màn này theo BRD.
 */
export default function TieuThuKeHoach() {
  const { planId: initial } = useLocalSearchParams<{ planId?: string }>();
  // Mở từ báo cáo theo vụ thì gồm cả kế hoạch đã chốt, để kế hoạch được chọn luôn có trong danh sách.
  const [closed, setClosed] = useState(initial !== undefined);
  const plans = usePlanOptions(closed);
  const [planId, setPlanId] = useState<string | null>(initial ?? null);
  const current = planId ?? plans.data?.[0]?.id ?? null;
  const c = useConsumption(current);
  // Kế hoạch vật nuôi không có định mức theo ha: không vẽ vạch, không ghi số định mức.
  const normed = hasNorm(c.data?.plan);
  if (plans.isPending) return <Loading />;
  if (plans.isLoadingError) return <LoadError onRetry={() => void plans.refetch()} />;
  return (
    <Screen
      bar={<AppBar title={vi.consumption.title} sub={vi.consumption.sub} />}
      footer={
        <GhostButton title={vi.consumption.toIssues} onPress={() => router.push('/DSPhieuXuat')} />
      }
    >
      <Strip text={vi.consumption.note} />
      <Check
        label={vi.consumption.showClosed}
        checked={closed}
        onPress={() => setClosed((v) => !v)}
      />
      {plans.data.length === 0 ? <Empty text={vi.consumption.empty} /> : null}
      {plans.data.length > 0 ? (
        <SelectField
          label={vi.consumption.plan}
          value={current}
          options={plans.data.map((p) => ({
            value: p.id,
            label: `${p.cropName} ${p.varietyName} · ${seasonName(p.seasonKind, p.seasonYear)} · ${planAmount(p)}`,
          }))}
          onChange={setPlanId}
        />
      ) : null}
      {current && c.isPending ? <Loading /> : null}
      {c.isError ? <LoadError onRetry={() => void c.refetch()} /> : null}
      {c.data && c.data.items.length === 0 ? <Empty text={vi.consumption.noMaterials} /> : null}
      {c.data && c.data.items.length > 0 ? (
        <Panel
          title={vi.consumption.byMaterial}
          sub={normed ? vi.consumption.normMark : vi.report.consumption.noNormLivestock}
        >
          <Legend
            items={[
              { tone: color.primary, text: vi.consumption.issued },
              ...(normed ? [{ tone: color.text, text: vi.consumption.norm }] : []),
            ]}
          />
          {c.data.items.map((m, i) => {
            const max = maxOf([normed ? m.norm : '0', m.issued, m.diary]);
            return (
              <View key={m.materialId} style={[ts.item, i > 0 && ts.itemLine]}>
                <View style={ts.vb}>
                  <Text style={ts.name} numberOfLines={2}>
                    {m.materialName}
                  </Text>
                  <View style={ts.track}>
                    <View style={[ts.fill, { width: pct(share(m.issued, max)) }]} />
                    {normed ? <View style={[ts.norm, { left: pct(share(m.norm, max)) }]} /> : null}
                  </View>
                </View>
                <View style={ts.nums}>
                  {[
                    ...(normed ? [[vi.consumption.norm, m.norm] as const] : []),
                    [vi.consumption.issued, m.issued] as const,
                    [vi.consumption.diary, m.diary] as const,
                  ].map(([k, v]) => (
                    <View key={k} style={ts.num}>
                      <Text style={ts.numLabel}>{k}</Text>
                      <Text style={ts.numValue}>{`${qty(v)} ${m.unit}`}</Text>
                    </View>
                  ))}
                </View>
              </View>
            );
          })}
        </Panel>
      ) : null}
    </Screen>
  );
}

const ts = StyleSheet.create({
  item: { gap: 6, paddingVertical: 8 },
  itemLine: { borderTopWidth: 1, borderTopColor: color.divider },
  vb: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  name: { width: 110, fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  track: {
    flex: 1,
    height: 14,
    backgroundColor: color.neutralSoft,
    borderTopRightRadius: 4,
    borderBottomRightRadius: 4,
  },
  fill: {
    position: 'absolute',
    left: 0,
    top: 0,
    bottom: 0,
    backgroundColor: color.primary,
    borderTopRightRadius: 4,
    borderBottomRightRadius: 4,
  },
  norm: { position: 'absolute', top: -3, bottom: -3, width: 2, backgroundColor: color.text },
  nums: { flexDirection: 'row', gap: 8 },
  num: { flex: 1 },
  numLabel: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  numValue: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
});
