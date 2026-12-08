import { useLocalSearchParams } from 'expo-router';
import { StyleSheet, Text, View } from 'react-native';
import { ApiClientError } from '@htx/api-client';
import { formatDateTime, formatNumber, vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { AppBar, Empty, fonts, LoadError, Loading, Screen } from '@/components/ui';
import { useWeatherDay } from '@/hooks/usePlatform';
import { dayTitle } from '@/logic/home';

/** Artboard ChiTietNgay (FN-29 B3): tổng quát, cao/thấp, tổng mưa; theo buổi Sáng, Chiều, Tối. */
export default function ChiTietNgay() {
  const { date } = useLocalSearchParams<{ date: string }>();
  const day = useWeatherDay(date);
  // 12:00 giờ Việt Nam của ngày đó để lấy thứ và ngày âm.
  const title = dayTitle(new Date(`${date}T05:00:00Z`));
  const d = day.data;
  const hour = Number(
    new Intl.DateTimeFormat('en-GB', {
      hour: '2-digit',
      hour12: false,
      timeZone: 'Asia/Ho_Chi_Minh',
    }).format(new Date()),
  );
  const currentPart = hour < 12 ? 'morning' : hour < 18 ? 'afternoon' : 'evening';

  return (
    <Screen bar={<AppBar title={title} />}>
      {day.isPending ? (
        <Loading />
      ) : day.isError ? (
        day.error instanceof ApiClientError && day.error.code === 'HQ_LOCATION_REQUIRED' ? (
          <Empty text={vi.weather.noLocation} />
        ) : (
          <LoadError text={day.error.message} onRetry={() => void day.refetch()} />
        )
      ) : d ? (
        <>
          <View style={{ flexDirection: 'row', alignItems: 'center', gap: space[2] }}>
            <Text style={[styles.muted, { flex: 1 }]}>📍 {vi.weather.hq(d.locationName)}</Text>
            <View style={styles.badge}>
              <Text style={styles.badgeText}>
                {d.kind === 'forecast' ? vi.weather.forecast : vi.weather.observed}
              </Text>
            </View>
          </View>
          <View style={styles.dark}>
            <Text style={styles.big}>{d.tempMaxC}°</Text>
            <Text style={styles.darkMain}>{d.summary}</Text>
            <Text style={styles.darkSub}>
              {vi.weather.hiLoRain(d.tempMaxC, d.tempMinC, formatNumber(d.rainMm))}
            </Text>
          </View>
          {d.parts.map((p) => (
            <View
              key={p.part}
              style={[
                styles.part,
                p.part === currentPart && d.kind === 'forecast' && styles.partNow,
              ]}
            >
              <View style={{ flexDirection: 'row', justifyContent: 'space-between' }}>
                <Text style={styles.partTitle}>{vi.weather.parts[p.part]}</Text>
                <Text style={styles.partTitle}>{p.tempC}°</Text>
              </View>
              <Text style={styles.muted}>{p.summary}</Text>
              <View style={styles.grid}>
                <Cell k={vi.weather.rain} v={`${formatNumber(p.rainMm)} ${vi.weather.mm}`} />
                <Cell k={vi.weather.chance} v={`${p.rainChancePct}%`} />
                <Cell k={vi.weather.windLabel} v={`${p.windKmh} ${p.windDir}`} />
                <Cell k={vi.weather.humidity} v={`${p.humidityPct}%`} />
              </View>
            </View>
          ))}
          <Text style={[styles.muted, { textAlign: 'center' }]}>
            {vi.weather.footer(formatDateTime(d.fetchedAt).slice(0, 11))}
            {d.stale ? ` · ${vi.weather.staleAt(formatDateTime(d.fetchedAt).slice(0, 5))}` : ''}
          </Text>
        </>
      ) : null}
    </Screen>
  );
}

function Cell({ k, v }: { k: string; v: string }) {
  return (
    <View style={styles.cell}>
      <Text style={styles.muted}>{k}</Text>
      <Text style={styles.cellV}>{v}</Text>
    </View>
  );
}

const styles = StyleSheet.create({
  muted: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  badge: {
    backgroundColor: color.secondarySoft,
    borderRadius: radius.pill,
    paddingHorizontal: space[2],
    paddingVertical: 2,
  },
  badgeText: { fontSize: fontSize.caption, color: color.secondary, fontFamily: fonts.bold },
  dark: { backgroundColor: color.sidebar, borderRadius: radius.lg, padding: space[4], gap: 2 },
  big: { fontSize: 44, color: color.textOnPrimary, fontFamily: fonts.heavy },
  darkMain: { fontSize: fontSize.body, color: color.textOnPrimary, fontFamily: fonts.bold },
  darkSub: { fontSize: fontSize.small, color: color.sidebarText, fontFamily: fonts.regular },
  part: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    padding: space[3],
    gap: space[2],
    borderWidth: 1,
    borderColor: 'transparent',
  },
  partNow: { borderColor: color.primary, borderWidth: 2 },
  partTitle: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  grid: { flexDirection: 'row', gap: space[2] },
  cell: {
    flex: 1,
    backgroundColor: color.surfaceAlt,
    borderRadius: radius.md,
    padding: space[2],
    gap: 2,
  },
  cellV: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
});
