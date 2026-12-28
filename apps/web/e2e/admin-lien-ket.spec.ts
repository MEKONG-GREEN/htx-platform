import { expect, test } from '@playwright/test';
import { vi } from '@htx/shared';
import { createPendingLink, loginAsAdmin } from './fixtures';

/**
 * Số yêu cầu chờ duyệt ở menu bên trái (FN-27). Test từ chối yêu cầu vừa tạo nên hai HTX mẫu không còn liên kết chờ,
 * chạy lại được.
 */
test('Web Admin: xử lý xong yêu cầu liên kết thì số chờ duyệt ở menu giảm ngay', async ({
  page,
  request,
}) => {
  const id = await createPendingLink(request);
  await loginAsAdmin(page);
  await page.goto(`/admin/links?tab=pending_admin&id=${id}`);
  const menu = page.locator('aside a[href="/admin/links"]');
  const pending = async () => Number(/\d+$/.exec(await menu.innerText())?.[0] ?? 0);
  const before = await pending();
  expect(before).toBeGreaterThan(0);

  const refuse = page.getByRole('dialog').getByText(vi.link.refuse, { exact: true });
  for (const choice of await refuse.all()) await choice.click();
  await page.locator('textarea[name="reason"]').fill('Thử E2E');
  await page.getByRole('button', { name: vi.link.decideButton(0, 2) }).click();

  await expect(page).toHaveURL(/done=rejected/);
  await expect.poll(pending).toBe(before - 1);
});
