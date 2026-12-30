import { randomUUID } from 'node:crypto';
import { expect, type APIRequestContext, type Page } from '@playwright/test';
import { vi } from '@htx/shared';

/** Địa chỉ API và Mailpit của máy dev; đổi bằng biến môi trường khi chạy nơi khác. */
const API_URL = process.env.E2E_API_URL ?? 'http://localhost:4000';
const MAILPIT_URL = process.env.E2E_MAILPIT_URL ?? 'http://localhost:8025';

/**
 * Tài khoản Admin mẫu do `pnpm backend:seed` tạo (SEED_DEMO=true). Mật khẩu mặc định của máy dev là devSeedPassword
 * trong apps/backend/cmd/seed; máy đặt SEED_PASSWORD khác thì đặt E2E_ADMIN_PASSWORD theo.
 */
const ADMIN_PHONE = process.env.E2E_ADMIN_PHONE ?? '0900000001';
const ADMIN_PASSWORD = process.env.E2E_ADMIN_PASSWORD ?? 'Htx@2026';

/** Tài khoản thử vừa tạo: SĐT, mật khẩu tạm (từ API khi công tắc OTP Tắt, từ email trong Mailpit khi Bật). */
export interface TempAccount {
  fullName: string;
  phone: string;
  tempPassword: string;
}

async function adminToken(request: APIRequestContext): Promise<string> {
  return apiToken(request, ADMIN_PHONE);
}

/** Token API của một tài khoản mẫu; các tài khoản mẫu dùng chung mật khẩu. */
async function apiToken(request: APIRequestContext, phone: string): Promise<string> {
  const res = await request.post(`${API_URL}/v1/auth/login`, {
    data: { phone, password: ADMIN_PASSWORD, deviceId: `e2e-${randomUUID()}` },
  });
  expect(res.ok(), 'Đăng nhập tài khoản mẫu: cần backend :4000 và dữ liệu seed').toBeTruthy();
  const body = (await res.json()) as { accessToken: string };
  return body.accessToken;
}

/** Mật khẩu tạm trong email gửi tới `email` (Mailpit), chờ tối đa vài giây vì email gửi qua outbox. */
async function tempPasswordFromMail(request: APIRequestContext, email: string): Promise<string> {
  let text = '';
  await expect
    .poll(
      async () => {
        const list = await request.get(`${MAILPIT_URL}/api/v1/search`, {
          params: { query: `to:${email}` },
        });
        const { messages } = (await list.json()) as { messages?: { ID: string }[] };
        const id = messages?.[0]?.ID;
        if (!id) return '';
        const msg = await request.get(`${MAILPIT_URL}/api/v1/message/${id}`);
        text = ((await msg.json()) as { Text?: string }).Text ?? '';
        return text;
      },
      { message: `Email mật khẩu tạm tới ${email} trong Mailpit`, timeout: 15_000 },
    )
    .not.toBe('');
  const match = /Mật khẩu tạm:\s*(\S+)/.exec(text);
  expect(match, 'Email có dòng "Mật khẩu tạm"').not.toBeNull();
  return match?.[1] ?? '';
}

/**
 * Admin mẫu tạo một tài khoản Admin mới (FN-08): SĐT, email ngẫu nhiên đuôi example.test, không phải dữ liệu thật.
 * Tài khoản mới luôn phải đổi mật khẩu tạm ở lần đăng nhập đầu.
 */
export async function createTempAccount(request: APIRequestContext): Promise<TempAccount> {
  const token = await adminToken(request);
  const suffix = String(Date.now()).slice(-7);
  const account = { fullName: `Thử E2E ${suffix}`, phone: `097${suffix}` };
  const email = `e2e-${suffix}@example.test`;
  const res = await request.post(`${API_URL}/v1/admin/accounts`, {
    headers: { authorization: `Bearer ${token}`, 'idempotency-key': randomUUID() },
    data: { ...account, email, role: 'admin' },
  });
  expect(res.status(), await res.text()).toBe(201);
  const created = (await res.json()) as { password: string | null; emailSent: boolean };
  const tempPassword = created.password ?? (await tempPasswordFromMail(request, email));
  return { ...account, tempPassword };
}

/** Đăng nhập trang Admin bằng tài khoản Admin mẫu. */
export async function loginAsAdmin(page: Page): Promise<void> {
  await page.goto('/admin/login');
  await page.getByLabel(vi.auth.phone).fill(ADMIN_PHONE);
  await page.getByLabel(vi.auth.password, { exact: true }).fill(ADMIN_PASSWORD);
  await page.getByRole('button', { name: vi.auth.submit }).click();
  await expect(page).toHaveURL('/admin/overview');
}

/** Danh mục trống (database vừa seed) thì thêm một vật tư để có dòng mà sửa. */
export async function ensureMaterial(request: APIRequestContext): Promise<void> {
  const url = `${API_URL}/v1/admin/catalog/materials`;
  const headers = { authorization: `Bearer ${await adminToken(request)}` };
  const list = await request.get(url, { headers });
  if (((await list.json()) as { total: number }).total > 0) return;
  const res = await request.post(url, {
    headers,
    data: { name: 'Phân thử E2E', group: 'fertilizer', unit: 'Bao', kgPerUnit: '50' },
  });
  expect(res.ok(), await res.text()).toBeTruthy();
}

/** Hai HTX mẫu và Quản lý HTX của mỗi bên (apps/backend/internal/seed). */
const VIEWER = { htxId: '0b5e1f7a-3c2d-4e8f-9a10-000000000001', phone: '0907555123' };
const OWNER = { htxId: '0b5e1f7a-3c2d-4e8f-9a10-000000000002', phone: '0939117871' };

/** Yêu cầu liên kết 2 loại dữ liệu giữa hai HTX mẫu, HTX có dữ liệu đã đồng ý nên đang chờ Admin duyệt. Trả id. */
export async function createPendingLink(request: APIRequestContext): Promise<string> {
  const as = async (who: typeof VIEWER) => {
    const token = await apiToken(request, who.phone);
    const headers = () => ({
      authorization: `Bearer ${token}`,
      'x-htx-id': who.htxId,
      'idempotency-key': randomUUID(),
    });
    const post = async (path: string, data: object) => {
      const res = await request.post(`${API_URL}${path}`, { headers: headers(), data });
      expect(res.ok(), await res.text()).toBeTruthy();
    };
    // HTX phải đồng ý điều khoản trước khi dùng các module.
    const terms = await request.get(`${API_URL}/v1/htx/terms`, { headers: headers() });
    const { version, acceptedVersion } = (await terms.json()) as {
      version: string;
      acceptedVersion: string | null;
    };
    if (acceptedVersion !== version) await post('/v1/htx/terms', { version });
    return post;
  };
  const viewer = await as(VIEWER);
  const owner = await as(OWNER);
  const id = randomUUID();
  await viewer('/v1/links', {
    id,
    ownerHtxId: OWNER.htxId,
    dataTypes: ['diary', 'yield'],
    months: 3,
  });
  await owner(`/v1/links/${id}/decision`, { decision: 'approve' });
  return id;
}
