import { expect, test, type Page } from '@playwright/test';
import { vi } from '@htx/shared';
import { ensureMaterial, loginAsAdmin } from './fixtures';

const LIST = '/admin/catalog/materials';
const t = vi.catalog.material;

const input = (page: Page, name: string) => page.locator(`#material input[name="${name}"]`);

const pickGroup = (page: Page, group: keyof typeof vi.catalog.materialGroup) =>
  page.locator('#material').getByText(vi.catalog.materialGroup[group], { exact: true }).click();

/**
 * Form vật tư (FN-03) khi đổi Nhóm. Test chỉ gõ vào form, không lưu nên không đổi danh mục; danh mục trống thì thêm
 * một vật tư để có dòng sửa.
 */
test.describe.serial('Web Admin: đổi nhóm trên form vật tư', () => {
  let page: Page;

  test.beforeAll(async ({ browser, request }) => {
    await ensureMaterial(request);
    page = await browser.newPage();
    await loginAsAdmin(page);
  });

  test.afterAll(async () => {
    await page.close();
  });

  test('thêm mới: đổi nhóm thì xóa trắng mọi ô đã nhập, nhóm vừa chọn giữ nguyên', async () => {
    await page.goto(`${LIST}?new=1`);
    const typed = {
      name: 'npk',
      unit: 'Bao',
      kgPerUnit: '50',
      referencePrice: '1000',
      minStock: '5',
    };
    for (const [name, value] of Object.entries(typed)) await input(page, name).fill(value);

    await pickGroup(page, 'seed');

    for (const name of Object.keys(typed)) await expect(input(page, name)).toHaveValue('');
    await expect(page.locator('#material input[name="group"]:checked')).toHaveValue('seed');
  });

  test('sửa vật tư đã có: đổi nhóm vẫn giữ tên và đơn vị', async () => {
    await page.goto(LIST);
    await page.getByRole('link', { name: vi.admin.edit, exact: true }).first().click();
    await expect(page.getByRole('dialog', { name: t.title2 })).toBeVisible();
    const name = await input(page, 'name').inputValue();
    const unit = await input(page, 'unit').inputValue();
    expect(name).not.toBe('');

    await pickGroup(page, 'fuel');
    await pickGroup(page, 'seed');

    await expect(input(page, 'name')).toHaveValue(name);
    await expect(input(page, 'unit')).toHaveValue(unit);
  });
});
