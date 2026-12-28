import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { ApiClientError } from '@htx/api-client';
import { formatDateTime, formatNumber, lunarOfIsoDate, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Icon, type IconName } from '@/components/icons';
import { AppBar, Empty, fonts, GhostButton, LoadError, Loading, Screen } from '@/components/ui';
import { useHome, useWeatherMonth } from '@/hooks/usePlatform';
import { readErrorText } from '@/logic/offlineRead';
import { degText, pctText, WEATHER_ICON } from '@/logic/weather';
import { lunarMonthsOf, monthGrid, shiftMonth } from '@/logic/calendar';
import { isoDay, vnDate } from '@/logic/home';

/** Artboard LichThoiTiet (FN-29 B1–B2): lịch tháng có âm lịch, mưa ước tính; dải dự báo 7 ngày tới. */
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
          icon="back"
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
          icon="chevron"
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
                  <Text
                    style={[
                      styles.lunar,
                      c.lunarMark && styles.lunarMark,
                      c.today && styles.onDarkSoft,
                    ]}
                  >
                    {c.lunar}
                  </Text>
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
        <View style={styles.legendItem}>
          <Text style={styles.legendMm}>{vi.weather.mm}</Text>
          <Text style={styles.muted}>{vi.weather.legendRain}</Text>
        </View>
      </View>
      <View style={{ gap: space[2] }}>
        <View style={styles.fcHead}>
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
          <LoadError text={readErrorText(w.error)} onRetry={() => void w.refetch()} />
        ) : (
          <ScrollView horizontal contentContainerStyle={{ gap: space[2] }}>
            {w.data.forecast.map((f) => {
              const l = lunarOfIsoDate(f.date);
              return (
                <Pressable
                  key={f.date}
                  accessibilityRole="button"
                  accessibilityLabel={`${f.date} ${f.summary}`}
                  onPress={() => openDay(f.date)}
                  style={styles.fc}
                >
                  <Text
                    style={styles.fcDate}
                  >{`${f.date.slice(8, 10)}/${f.date.slice(5, 7)}`}</Text>
                  <Text style={styles.fcLunar}>{`${l.day}/${l.month}`}</Text>
                  <Icon
                    name={WEATHER_ICON[f.condition]}
                    size={26}
                    strokeWidth={1.6}
                    color={color.secondary}
                  />
                  <Text
                    style={styles.fcTemp}
                  >{`${degText(f.tempMaxC)}/${degText(f.tempMinC)}`}</Text>
                  <Text style={styles.fcRain}>{pctText(f.rainChancePct)}</Text>
                </Pressable>
              );
            })}
          </ScrollView>
        )}
        {w.data ? <Text style={styles.muted}>{vi.weather.source[w.data.source]}</Text> : null}
      </View>
    </Screen>
  );
}

function NavBtn({ icon, a11y, onPress }: { icon: IconName; a11y: string; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={a11y}
      onPress={onPress}
      style={styles.navBtn}
    >
      <Icon name={icon} size={20} strokeWidth={2} color={color.text} />
    </Pressable>
  );
}

function Legend({ swatch, text }: { swatch: object; text: string }) {
  return (
    <View style={styles.legendItem}>
      <View style={[styles.swatch, swatch]} />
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
    borderColor: color.divider,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
  },
  month: { fontSize: 18, letterSpacing: -0.4, color: color.text, fontFamily: fonts.heavy },
  muted: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  cal: { gap: 4 },
  row: { flexDirection: 'row', gap: 4 },
  cell: { flex: 1, minHeight: 62 },
  head: {
    minHeight: 20,
    textAlign: 'center',
    fontSize: fontSize.small,
    letterSpacing: 0.5,
    color: color.textMuted,
    fontFamily: fonts.bold,
  },
  day: {
    borderRadius: 10,
    alignItems: 'center',
    paddingTop: 5,
    borderWidth: 1,
    borderColor: color.divider,
    backgroundColor: color.surface,
  },
  mark: { backgroundColor: color.primarySoft, borderColor: color.primaryBorder },
  today: { backgroundColor: color.primary, borderColor: color.primary },
  onDark: { color: color.textOnPrimary },
  onDarkSoft: { color: color.primarySoft },
  dayNo: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  lunar: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  lunarMark: { color: color.primary, fontFamily: fonts.bold },
  rain: { fontSize: fontSize.small, marginTop: 2, color: color.secondary, fontFamily: fonts.bold },
  legend: { flexDirection: 'row', flexWrap: 'wrap', gap: 14, alignItems: 'center' },
  legendItem: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  legendMm: { fontSize: fontSize.small, color: color.secondary, fontFamily: fonts.bold },
  swatch: { width: 12, height: 12, borderRadius: 4, borderWidth: 1 },
  fcHead: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'baseline',
    marginTop: space[1],
  },
  section: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.heavy },
  fc: {
    width: 64,
    backgroundColor: color.surface,
    borderRadius: 14,
    borderWidth: 1,
    borderColor: color.divider,
    paddingVertical: 10,
    alignItems: 'center',
    gap: 2,
  },
  fcDate: { fontSize: fontSize.caption, color: color.text, fontFamily: fonts.bold },
  fcLunar: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  fcTemp: { fontSize: fontSize.caption, color: color.text, fontFamily: fonts.bold },
  fcRain: { fontSize: fontSize.small, color: color.secondary, fontFamily: fonts.bold },
});
