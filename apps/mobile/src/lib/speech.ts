import { requireOptionalNativeModule } from 'expo';

/**
 * Bản app có module native nhận dạng giọng nói hay không. Expo Go không có module này
 * (expo-speech-recognition không nằm trong Expo Go), dev build và bản build bằng EAS thì có.
 * Thiếu module mà vẫn import expo-speech-recognition thì app crash ngay, nên kiểm trước khi nạp.
 */
export const speechSupported = requireOptionalNativeModule('ExpoSpeechRecognition') != null;
