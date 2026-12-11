import { describe, expect, it } from 'vitest';
import { clientIpFromHeaders, parseIp } from './clientIp';

const h = (entries: Record<string, string>) => new Headers(entries);

describe('parseIp', () => {
  it.each([
    '1.2.3.4',
    '255.255.255.255',
    '0.0.0.0',
    '::1',
    '::',
    '2001:db8::8a2e:370:7334',
    'fe80::1',
    '::ffff:192.168.1.1',
    '1:2:3:4:5:6:7:8',
  ])('accepts %s', (ip) => expect(parseIp(ip)).toBe(ip));

  it('strips whitespace', () => {
    expect(parseIp('  10.0.0.1 ')).toBe('10.0.0.1');
  });

  it.each([
    '',
    'abc',
    '256.1.1.1',
    '01.2.3.4',
    '1.2.3',
    '1.2.3.4:80',
    '1.2.3.4\r\nX-Evil: 1',
    '1.2.3.4 5.6.7.8',
    '1::2::3',
    '1:2:3:4:5:6:7:8:9',
    '1:2:3:4:5:6:7',
    '12345::1',
    '::ffff:1.2.3.999',
    '[::1]',
  ])('rejects %j', (ip) => expect(parseIp(ip)).toBeUndefined());
});

describe('clientIpFromHeaders', () => {
  it('takes the first x-forwarded-for entry', () => {
    expect(clientIpFromHeaders(h({ 'x-forwarded-for': '203.0.113.7, 10.0.0.1' }))).toBe(
      '203.0.113.7',
    );
  });

  it('falls back to x-real-ip when x-forwarded-for is absent', () => {
    expect(clientIpFromHeaders(h({ 'x-real-ip': '2001:db8::1' }))).toBe('2001:db8::1');
  });

  it('does not fall back to x-real-ip when x-forwarded-for is invalid', () => {
    expect(
      clientIpFromHeaders(h({ 'x-forwarded-for': 'evil', 'x-real-ip': '1.2.3.4' })),
    ).toBeUndefined();
  });

  it('returns undefined when no header is present', () => {
    expect(clientIpFromHeaders(h({}))).toBeUndefined();
  });
});
