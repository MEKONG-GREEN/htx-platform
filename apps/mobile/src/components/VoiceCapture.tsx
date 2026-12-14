import { lazy, Suspense } from 'react';
import { vi } from '@htx/shared';
import { Strip } from './ui';
import { speechSupported } from '@/lib/speech';

// Chỉ nạp expo-speech-recognition khi máy có module native; Metro chỉ chạy tệp này lúc import() được gọi.
const VoiceCaptureNative = lazy(() =>
  import('./VoiceCaptureNative').then((m) => ({ default: m.VoiceCaptureNative })),
);

/**
 * Nói để điền hồ sơ (FN-13 B3, G5-03). Bản app không có nhận dạng giọng nói (Expo Go) thì báo nhập tay,
 * không crash; dùng dev build hoặc bản EAS để thử chức năng này.
 */
export function VoiceCapture(props: { understood: number | null; onText: (text: string) => void }) {
  if (!speechSupported) return <Strip text={vi.staff.voiceUnavailable} />;
  return (
    <Suspense fallback={null}>
      <VoiceCaptureNative {...props} />
    </Suspense>
  );
}
