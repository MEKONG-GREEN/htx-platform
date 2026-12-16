import { expect, test, type Page } from '@playwright/test';
import { vi } from '@htx/shared';
import { createTempAccount, type TempAccount } from './fixtures';

const NEW_PASSWORD_URL = '/admin/login/new-password';

async function login(page: Page, phone: string, password: string): Promise<void> {
  await page.goto('/admin/login');
  await page.getByLabel(vi.auth.phone).fill(phone);
  await page.getByLabel(vi.auth.password, { exact: true }).fill(password);
  await page.getByRole('button', { name: vi.auth.submit }).click();
}

/** Ô mật khẩu mới và ô nhập lại trên màn Đặt mật khẩu mới. */
function passwordFields(page: Page) {
  return {
    password: page.locator('input[name="password"]'),
    confirm: page.locator('input[name="confirm"]'),
    save: page.getByRole('button', { name: vi.newPassword.save }),
  };
}

/**
 * Đăng nhập web Admin bằng mật khẩu tạm (FN-09 B3, AC-03): phải đặt mật khẩu mới trước khi vào trang Admin, thay cho
 * lỗi "Không kết nối được máy chủ" trước đây. Một tài khoản đi hết luồng nên các bước chạy nối tiếp trên cùng một
 * trang (một phiên đăng nhập): API giới hạn mỗi tài khoản 5 lần đăng nhập mỗi phút (LoginPerAccountPerMinute).
 */
test.describe.serial('Web Admin: đăng nhập bằng mật khẩu tạm', () => {
  let account: TempAccount;
  let page: Page;
  const newPassword = `Ruonglua${Date.now() % 10_000}`;

  test.beforeAll(async ({ browser, request }) => {
    account = await createTempAccount(request);
    page = await browser.newPage();
  });

  test.afterAll(async () => {
    await page.close();
  });

  test('đăng nhập bằng mật khẩu tạm thì vào màn Đặt mật khẩu mới, không vào được trang Admin', async () => {
    await login(page, account.phone, account.tempPassword);
    await expect(page).toHaveURL(NEW_PASSWORD_URL);
    await expect(page.getByRole('heading', { name: vi.newPassword.title })).toBeVisible();

    await page.goto('/admin/overview');
    await expect(page).toHaveURL(NEW_PASSWORD_URL);
  });

  test('báo lỗi đúng ô khi mật khẩu yếu, hai ô không khớp, hoặc trùng mật khẩu tạm', async () => {
    await page.goto(NEW_PASSWORD_URL);
    const f = passwordFields(page);

    await f.password.fill('abc');
    await f.confirm.fill('abd');
    await f.save.click();
    await expect(page.getByText(vi.newPassword.weak)).toBeVisible();
    await expect(page.getByText(vi.newPassword.mismatch)).toBeVisible();
    await expect(f.password).toHaveAttribute('aria-invalid', 'true');
    await expect(f.confirm).toHaveAttribute('aria-invalid', 'true');

    // API từ chối mật khẩu mới trùng mật khẩu hiện tại; lỗi hiện dưới ô mật khẩu mới.
    await f.password.fill(account.tempPassword);
    await f.confirm.fill(account.tempPassword);
    await f.save.click();
    await expect(page.locator('#password-error')).not.toHaveText(vi.newPassword.weak);
    await expect(page.locator('#password-error')).toBeVisible();
    await expect(f.confirm).not.toHaveAttribute('aria-invalid', 'true');
    await expect(page).toHaveURL(NEW_PASSWORD_URL);
  });

  test('nút Hiện, Ẩn đổi ô mật khẩu giữa chữ thường và dấu chấm', async () => {
    await page.goto(NEW_PASSWORD_URL);
    const { password } = passwordFields(page);
    await password.fill(newPassword);

    await expect(password).toHaveAttribute('type', 'password');
    await page.getByRole('button', { name: vi.main.show }).first().click();
    await expect(password).toHaveAttribute('type', 'text');
    await page.getByRole('button', { name: vi.main.hide }).click();
    await expect(password).toHaveAttribute('type', 'password');
  });

  test('đặt mật khẩu hợp lệ thì vào Bảng điều khiển, ô góc phải có tên và vai trò', async () => {
    await page.goto(NEW_PASSWORD_URL);
    const f = passwordFields(page);
    await f.password.fill(newPassword);
    await f.confirm.fill(newPassword);
    await f.save.click();

    await expect(page).toHaveURL('/admin/overview');
    const userMenu = page.getByRole('button', { name: vi.admin.userMenu });
    await expect(userMenu).toContainText(account.fullName);
    await expect(userMenu).toContainText(vi.account.role.admin);

    // Đã đổi mật khẩu: mở lại màn đặt mật khẩu thì về trang Admin.
    await page.goto(NEW_PASSWORD_URL);
    await expect(page).toHaveURL('/admin/overview');
  });

  test('mật khẩu tạm hết hiệu lực, mật khẩu mới đăng nhập thẳng vào trang Admin', async () => {
    await login(page, account.phone, account.tempPassword);
    await expect(page).toHaveURL('/admin/login');
    await expect(page.getByRole('alert')).toBeVisible();

    await login(page, account.phone, newPassword);
    await expect(page).toHaveURL('/admin/overview');
  });

  test('bấm ô người dùng, Đăng xuất thì về trang đăng nhập', async () => {
    // Tiếp phiên vừa đăng nhập bằng mật khẩu mới ở bước trước.
    await page.goto('/admin/overview');

    await page.getByRole('button', { name: vi.admin.userMenu }).click();
    const signOut = page.getByRole('menuitem', { name: vi.auth.signOut });
    await expect(signOut).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(signOut).toBeHidden();

    await page.getByRole('button', { name: vi.admin.userMenu }).click();
    await signOut.click();
    await expect(page).toHaveURL('/admin/login');
    await page.goto('/admin/overview');
    await expect(page).toHaveURL('/admin/login');
  });
});
