import { expect, test } from '@playwright/test';
import { vi } from '@htx/shared';
import { loginAsAdmin } from './fixtures';

/** Web Admin ở bề ngang điện thoại: menu mở, đóng được; trang không tràn ngang; ngăn kéo không bị thanh trên che. */
test.describe('Web Admin: màn hẹp 390 px', () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test('menu, trang danh sách và ngăn kéo dùng được', async ({ page }) => {
    await loginAsAdmin(page);
    const menu = page.getByRole('button', { name: vi.admin.menu, exact: true });
    const nav = page.getByRole('navigation', { name: vi.admin.menu });
    await expect(nav).toBeHidden();

    await menu.click();
    await expect(nav).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(nav).toBeHidden();

    await menu.click();
    await nav.getByRole('button', { name: vi.admin.navManage }).click();
    await nav.locator('a[href="/admin/htx"]').click();
    await expect(page).toHaveURL('/admin/htx');
    await expect(nav).toBeHidden();

    await page.goto('/admin/catalog/materials?new=1');
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(0);
    // Bấm được nút Đóng nghĩa là thanh trên không nằm đè lên đầu ngăn kéo.
    await page.getByRole('link', { name: vi.admin.close, exact: true }).click();
    await expect(page.locator('#material')).toHaveCount(0);
  });
});
