import { ExpoSpeechRecognitionModule, useSpeechRecognitionEvent } from 'expo-speech-recognition';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Icon } from './icons';
import { Badge } from './production';
import { Card, fonts } from './ui';

/**
 * Nói để điền hồ sơ (FN-13 B3, G5-03): dùng nhận dạng tiếng Việt có sẵn của điện thoại qua expo-speech-recognition.
 * Câu nói chỉ ở trên máy, không ghi log; màn cha tách thông tin và cho người dùng soát lại trước khi lưu.
 * Chỉ import qua VoiceCapture: import thẳng tệp này trên bản app thiếu module native (Expo Go) sẽ làm crash.
 */
export function VoiceCaptureNative({
  understood,
  onText,
}: {
  understood: number | null;
  onText: (text: string) => void;
}) {
  const [listening, setListening] = useState(false);
  const [text, setText] = useState('');
  const [problem, setProblem] = useState<string | null>(null);

  useSpeechRecognitionEvent('start', () => setListening(true));
  useSpeechRecognitionEvent('end', () => setListening(false));
  useSpeechRecognitionEvent('result', (e) => {
    const t = e.results[0]?.transcript ?? '';
    setText(t);
    if (e.isFinal) onText(t);
  });
  useSpeechRecognitionEvent('error', (e) => {
    setListening(false);
    setProblem(e.error === 'not-allowed' ? vi.staff.voiceDenied : vi.staff.voiceUnavailable);
  });

  const toggle = async () => {
    if (listening) {
      ExpoSpeechRecognitionModule.stop();
      return;
    }
    setProblem(null);
    if (!ExpoSpeechRecognitionModule.isRecognitionAvailable()) {
      setProblem(vi.staff.voiceUnavailable);
      return;
    }
    const perm = await ExpoSpeechRecognitionModule.requestPermissionsAsync();
    if (!perm.granted) {
      setProblem(vi.staff.voiceDenied);
      return;
    }
    setText('');
    ExpoSpeechRecognitionModule.start({ lang: 'vi-VN', interimResults: true, continuous: false });
  };

  return (
    <View style={styles.wrap}>
      <Card style={styles.card}>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={listening ? vi.staff.voiceStop : vi.staff.voiceStart}
          onPress={() => void toggle()}
          style={[styles.mic, listening && styles.micOn]}
        >
          {listening ? (
            <Icon name="stop" size={26} filled color={color.textOnPrimary} />
          ) : (
            <Icon name="mic" size={30} strokeWidth={2} color={color.textOnPrimary} />
          )}
        </Pressable>
        <Text style={styles.quote}>{text ? `“${text}”` : vi.staff.voiceHint}</Text>
      </Card>
      <View style={styles.row}>
        {understood !== null ? (
          <Badge text={vi.staff.voiceUnderstood(understood)} tone="ok" />
        ) : null}
        <Text style={styles.note}>
          {problem ?? (listening ? vi.staff.voiceListening : vi.staff.voiceStart)}
        </Text>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: space[2] },
  card: { alignItems: 'center', gap: space[3], paddingVertical: space[4] },
  mic: {
    width: 72,
    height: 72,
    borderRadius: radius.pill,
    backgroundColor: color.primary,
    alignItems: 'center',
    justifyContent: 'center',
  },
  micOn: { backgroundColor: color.danger },
  quote: {
    fontSize: fontSize.body,
    lineHeight: 22,
    color: color.textSecondary,
    textAlign: 'center',
    fontFamily: fonts.regular,
  },
  row: { flexDirection: 'row', alignItems: 'center', gap: space[2], flexWrap: 'wrap' },
  note: {
    fontSize: fontSize.small,
    color: color.textMuted,
    flexShrink: 1,
    fontFamily: fonts.regular,
  },
});
