import { describe, expect, it } from 'vitest';
import { unconvertedText } from './report';

describe('unconvertedText', () => {
  it('nêu tên từng vật tư chưa đổi được ra kg', () => {
    expect(unconvertedText(['Kali (Bao 20kg)', 'NPK (Bao 20kg)'])).toContain(
      'Kali (Bao 20kg), NPK (Bao 20kg)',
    );
  });

  it('không hiện gì khi tính đủ hoặc máy chủ bản cũ chưa trả danh sách', () => {
    expect(unconvertedText([])).toBeNull();
    expect(unconvertedText(undefined)).toBeNull();
  });
});
