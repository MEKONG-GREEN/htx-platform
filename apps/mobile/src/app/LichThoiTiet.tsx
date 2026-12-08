import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { ApiClientError } from '@htx/api-client';
import { formatDateTime, formatNumber, lunarOfIsoDate, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { AppBar, Empty, fonts, GhostButton, LoadError, Loading, Screen } from '@/components/ui';
import { useHome, useWeatherMonth } from '@/hooks/usePlatform';
import { lunarMonthsOf, monthGrid, shiftMonth } from '@/logic/calendar';
import { isoDay, vnDate } from '@/logic/home';

/** Artboard LichThoiTiet (FN-29 B1–B2): lịch tháng có âm lịch, mưa thực đo; dải dự báo 7 ngày tới. */
export default function LichThoiTiet() {
  const now = new Date();
  const today = vnDate(now);
  const todayIso = isoDay(now);
  const [ym, setYm] = useState({ year: today.y, month: today.m });
  const home = useHome();
  const w = useWeatherMonth(ym.year, ym.month);
  const [l1, l2] = lunarMonthsOf(ym.year, ym.month);
  const noLocation = w.error instanceof ApiClientError && w.error.code === 'HQ_LOCATION_REQUIRED';
  const weeks = monthGrid(ym.year, ym.month, w.data?.observed ?? [], todayIso);
  const openDay = (iso: string) => router.push({ pathname: '/ChiTietNgay', params: { date: iso } });

  return (
    <Screen
      bar={
        <AppBar
          title={vi.weather.title}
          right={
            <GhostButton
              small
              title={vi.weather.today}
              onPress={() => setYm({ year: today.y, month: today.m })}
            />
          }
        />
      }
    >
      <View style={styles.monthNav}>
        <NavBtn
          label="‹"
          a11y={vi.weather.prevMonth}
          onPress={() => setYm(shiftMonth(ym.year, ym.month, -1))}
        />
        <View style={{ flex: 1, alignItems: 'center' }}>
          <Text style={styles.month}>{vi.weather.month(ym.month, ym.year)}</Text>
          <Text style={styles.muted}>
            {vi.weather.lunarMonths(l1, l2)}
            {home.data ? ` · ${vi.weather.hq(home.data.htxName)}` : ''}
          </Text>
        </View>
        <NavBtn
          label="›"
          a11y={vi.weather.nextMonth}
          onPress={() => setYm(shiftMonth(ym.year, ym.month, 1))}
        />
      </View>
      <View style={styles.cal}>
        <View style={styles.row}>
          {vi.weather.weekdays.map((d) => (
            <Text key={d} style={[styles.cell, styles.head]}>
              {d}
            </Text>
          ))}
        </View>
        {weeks.map((week, i) => (
          <View key={i} style={styles.row}>
            {week.map((c, j) =>
              c ? (
                <Pressable
                  key={c.iso}
                  accessibilityRole="button"
                  accessibilityLabel={c.iso}
                  onPress={() => openDay(c.iso)}
                  style={[
                    styles.cell,
                    styles.day,
                    c.lunarMark && styles.mark,
                    c.today && styles.today,
                  ]}
                >
                  <Text style={[styles.dayNo, c.today && styles.onDark]}>{c.day}</Text>
                  <Text style={[styles.lunar, c.today && styles.onDark]}>{c.lunar}</Text>
                  {c.rainMm && c.rainMm !== '0' ? (
                    <Text style={[styles.rain, c.today && styles.onDark]}>
                      {formatNumber(c.rainMm)} {vi.weather.mm}
                    </Text>
                  ) : null}
                </Pressable>
              ) : (
                <View key={`e${j}`} style={styles.cell} />
              ),
            )}
          </View>
        ))}
      </View>
      <View style={styles.legend}>
        <Legend swatch={styles.today} text={vi.weather.legendToday} />
        <Legend swatch={styles.mark} text={vi.weather.legendLunar} />
        <Text style={[styles.muted, { color: color.secondary }]}>
          {vi.weather.mm} <Text style={styles.muted}>{vi.weather.legendRain}</Text>
        </Text>
      </View>
      <View style={{ gap: space[2] }}>
        <View style={{ flexDirection: 'row', justifyContent: 'space-between' }}>
          <Text style={styles.section}>{vi.weather.next7}</Text>
          {w.data ? (
            <Text style={[styles.muted, w.data.stale && { color: color.warning }]}>
              {(w.data.stale ? vi.weather.staleAt : vi.weather.forecastAt)(
                formatDateTime(w.data.fetchedAt).slice(0, 5),
              )}
            </Text>
          ) : null}
        </View>
        {w.isPending ? (
          <Loading />
        ) : noLocation ? (
          <Empty text={vi.weather.noLocation} />
        ) : w.isError ? (
          <LoadError text={w.error.message} onRetry={() => void w.refetch()} />
        ) : (
          <ScrollView horizontal contentContainerStyle={{ gap: space[2] }}>
            {w.data.forecast.map((f) => {
              const l = lunarOfIsoDate(f.date);
              return (
                <Pressable
                  key={f.date}
                  accessibilityRole="button"
                  onPress={() => openDay(f.date)}
                  style={styles.fc}
                >
                  <Text
                    style={styles.fcDate}
                  >{`${f.date.slice(8, 10)}/${f.date.slice(5, 7)}`}</Text>
                  <Text style={styles.muted}>{`${l.day}/${l.month}`}</Text>
                  <Text style={styles.fcTemp}>{`${f.tempMaxC}°/${f.tempMinC}°`}</Text>
                  <Text style={styles.rain}>{`${f.rainChancePct}%`}</Text>
                </Pressable>
              );
            })}
          </ScrollView>
        )}
      </View>
    </Screen>
  );
}

function NavBtn({ label, a11y, onPress }: { label: string; a11y: string; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={a11y}
      onPress={onPress}
      style={styles.navBtn}
    >
      <Text style={styles.navText}>{label}</Text>
    </Pressable>
  );
}

function Legend({ swatch, text }: { swatch: object; text: string }) {
  return (
    <View style={{ flexDirection: 'row', alignItems: 'center', gap: 4 }}>
      <View style={[{ width: 14, height: 14, borderRadius: radius.sm }, swatch]} />
      <Text style={styles.muted}>{text}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  monthNav: { flexDirection: 'row', alignItems: 'center', gap: space[2] },
  navBtn: {
    width: size.touchTarget,
    height: size.touchTarget,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: color.border,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
  },
  navText: { fontSize: fontSize.title, color: color.text, fontFamily: fonts.bold },
  month: { fontSize: fontSize.title, color: color.text, fontFamily: fonts.heavy },
  muted: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  cal: { backgroundColor: color.surface, borderRadius: radius.lg, padding: space[2], gap: 4 },
  row: { flexDirection: 'row', gap: 4 },
  cell: { flex: 1, minHeight: 62 },
  head: {
    minHeight: 24,
    textAlign: 'center',
    fontSize: fontSize.caption,
    color: color.textMuted,
    fontFamily: fonts.bold,
  },
  day: {
    borderRadius: radius.md,
    alignItems: 'center',
    paddingTop: 4,
    borderWidth: 1,
    borderColor: 'transparent',
  },
  mark: { backgroundColor: color.primarySoft, borderColor: color.primaryBorder, borderWidth: 1 },
  today: { backgroundColor: color.primary, borderColor: color.primary },
  onDark: { color: color.textOnPrimary },
  dayNo: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  lunar: { fontSize: 11, color: color.textMuted, fontFamily: fonts.regular },
  rain: { fontSize: 11, color: color.secondary, fontFamily: fonts.bold },
  legend: { flexDirection: 'row', flexWrap: 'wrap', gap: space[3], alignItems: 'center' },
  section: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  fc: {
    width: 72,
    minHeight: 64,
    backgroundColor: color.surface,
    borderRadius: radius.md,
    padding: space[2],
    alignItems: 'center',
    gap: 2,
  },
  fcDate: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  fcTemp: { fontSize: fontSize.caption, color: color.text, fontFamily: fonts.bold },
});
