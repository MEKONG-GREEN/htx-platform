import { afterEach, describe, expect, it, vi } from 'vitest';

// Tái hiện lỗi: Expo Go không có module ExpoSpeechRecognition, app phải biết để không nạp expo-speech-recognition.
describe('speechSupported', () => {
  afterEach(() => {
    vi.resetModules();
    vi.doUnmock('expo');
  });

  const load = async (native: object | null) => {
    const lookup = vi.fn(() => native);
    vi.doMock('expo', () => ({ requireOptionalNativeModule: lookup }));
    const { speechSupported } = await import('./speech');
    return { speechSupported, lookup };
  };

  it('là false khi bản app không có module native (Expo Go)', async () => {
    const { speechSupported, lookup } = await load(null);
    expect(speechSupported).toBe(false);
    expect(lookup).toHaveBeenCalledWith('ExpoSpeechRecognition');
  });

  it('là true trên dev build hoặc bản EAS có module', async () => {
    const { speechSupported } = await load({});
    expect(speechSupported).toBe(true);
  });
});
