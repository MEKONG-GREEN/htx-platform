import { useLocalSearchParams } from 'expo-router';
import { StyleSheet, Text, View } from 'react-native';
import { ApiClientError } from '@htx/api-client';
import { formatDateTime, vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Icon } from '@/components/icons';
import { PhotoHero, type ShadeStop } from '@/components/PhotoHero';
import { Badge } from '@/components/production';
import { AppBar, Empty, fonts, LoadError, Loading, Screen } from '@/components/ui';
import { useWeatherDay } from '@/hooks/usePlatform';
import { readErrorText } from '@/logic/offlineRead';
import { dayTitle } from '@/logic/home';
import { degText, hasNightRain, mmText, NO_VALUE, pctText, windText } from '@/logic/weather';
import HERO from '../../assets/images/hero-home.jpg';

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
          <LoadError text={readErrorText(day.error)} onRetry={() => void day.refetch()} />
        )
      ) : d ? (
        <>
          <View style={styles.loc}>
            <Icon name="pin" size={18} color={color.primary} />
            <Text style={styles.locText}>{vi.weather.hq(d.locationName)}</Text>
            <Badge
              text={d.kind === 'forecast' ? vi.weather.forecast : vi.weather.observed}
              tone="info"
            />
          </View>
          <PhotoHero source={HERO} shade={SHADE_DAY} style={styles.hero}>
            <View style={styles.heroRow}>
              <Text style={styles.big}>{degText(d.tempMaxC)}</Text>
              <View style={styles.heroText}>
                <Text style={styles.darkMain}>{d.summary}</Text>
                <Text style={styles.darkSub}>
                  {vi.weather.hiLoRain(degText(d.tempMaxC), degText(d.tempMinC), mmText(d.rainMm))}
                </Text>
                {hasNightRain(d.rainNightMm) ? (
                  <Text style={styles.darkSub}>{vi.weather.nightRain(mmText(d.rainNightMm))}</Text>
                ) : null}
              </View>
            </View>
          </PhotoHero>
          {d.parts.map((p) => (
            <View
              key={p.part}
              style={[
                styles.part,
                p.part === currentPart && d.kind === 'forecast' && styles.partNow,
              ]}
            >
              <View style={styles.partHead}>
                <View style={styles.partText}>
                  <Text style={styles.partTitle}>{vi.weather.parts[p.part]}</Text>
                  <Text style={styles.partSub}>{p.summary}</Text>
                </View>
                <Text style={styles.partTemp}>{degText(p.tempC)}</Text>
              </View>
              <View style={styles.grid}>
                <Cell
                  k={vi.weather.rain}
                  v={p.rainMm === null ? NO_VALUE : `${mmText(p.rainMm)} ${vi.weather.mm}`}
                />
                <Cell k={vi.weather.chance} v={pctText(p.rainChancePct)} />
                <Cell k={vi.weather.windLabel} v={windText(p.windKmh, p.windDir)} />
                <Cell k={vi.weather.humidity} v={pctText(p.humidityPct)} />
              </View>
            </View>
          ))}
          <Text style={styles.footer}>
            {vi.weather.footer(formatDateTime(d.fetchedAt).slice(0, 11))}
            {d.stale ? ` · ${vi.weather.staleAt(formatDateTime(d.fetchedAt).slice(0, 5))}` : ''}
          </Text>
          <Text style={styles.footer}>{vi.weather.source[d.source]}</Text>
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

/** Lớp phủ ảnh tổng quát ngày: tối dần xuống dưới để chữ trắng đọc được. */
const SHADE_DAY: ShadeStop[] = [
  { at: 0, color: color.scrim, opacity: 0.35 },
  { at: 1, color: color.scrim, opacity: 0.68 },
];

const styles = StyleSheet.create({
  muted: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  loc: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  locText: { flex: 1, fontSize: 15, color: color.text, fontFamily: fonts.bold },
  hero: { borderRadius: radius.lg },
  heroRow: {
    flexDirection: 'row',
    alignItems: 'flex-end',
    gap: space[4],
    paddingTop: 44,
    paddingHorizontal: space[4],
    paddingBottom: space[4],
  },
  heroText: { flex: 1 },
  big: {
    fontSize: 48,
    lineHeight: 52,
    letterSpacing: -1.5,
    color: color.textOnPrimary,
    fontFamily: fonts.heavy,
    textShadowColor: color.textShadow,
    textShadowRadius: 6,
  },
  darkMain: {
    fontSize: fontSize.body,
    lineHeight: 22,
    color: color.textOnPrimary,
    fontFamily: fonts.bold,
    textShadowColor: color.textShadow,
    textShadowRadius: 6,
  },
  darkSub: {
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.sidebarText,
    fontFamily: fonts.regular,
  },
  part: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    paddingVertical: 14,
    paddingHorizontal: space[4],
    gap: 10,
    borderWidth: 1,
    borderColor: color.divider,
  },
  partNow: { borderColor: color.secondary, borderWidth: 2 },
  partHead: { flexDirection: 'row', alignItems: 'center', gap: space[3] },
  partText: { flex: 1 },
  partTitle: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  partSub: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  partTemp: {
    fontSize: 30,
    letterSpacing: -0.9,
    color: color.text,
    fontFamily: fonts.heavy,
  },
  grid: {
    flexDirection: 'row',
    gap: 6,
    paddingTop: 10,
    borderTopWidth: 1,
    borderTopColor: color.divider,
  },
  cell: { flex: 1 },
  cellV: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  footer: {
    fontSize: fontSize.caption,
    textAlign: 'center',
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
});
