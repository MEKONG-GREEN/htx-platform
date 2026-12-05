// ESLint dùng chung cho cả monorepo. Luật nào máy kiểm được thì đặt ở đây để CI chặn,
// không để reviewer phải nhắc. Xem docs/conventions.md.
import js from '@eslint/js';
import reactHooks from 'eslint-plugin-react-hooks';
import globals from 'globals';
import tseslint from 'typescript-eslint';

const VIETNAMESE = 'àáạảãâầấậẩẫăằắặẳẵèéẹẻẽêềếệểễìíịỉĩòóọỏõôồốộổỗơờớợởỡùúụủũưừứựửữỳýỵỷỹđ';

const uiRules = {
  'no-restricted-syntax': [
    'error',
    {
      selector: 'Literal[value=/^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/]',
      message: 'Không viết mã màu hex trong app; lấy màu từ @htx/ui-tokens.',
    },
    {
      selector: `JSXText[value=/[${VIETNAMESE}]/i]`,
      message: 'Chữ hiển thị đặt trong packages/shared/src/i18n/vi.ts, không viết thẳng trong JSX.',
    },
  ],
};

const apiModuleImports = [
  {
    group: ['../*/*.repository.js'],
    message: 'Không import repository của module khác; gọi qua service mà module đó export.',
  },
];

export default tseslint.config(
  {
    ignores: [
      '**/node_modules/**',
      '**/dist/**',
      '**/.next/**',
      '**/.expo/**',
      '**/.turbo/**',
      '**/coverage/**',
      '**/generated/**',
      '**/next-env.d.ts',
      '**/expo-env.d.ts',
    ],
  },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    languageOptions: { globals: { ...globals.node } },
    rules: {
      '@typescript-eslint/no-explicit-any': 'error',
      '@typescript-eslint/ban-ts-comment': [
        'error',
        { 'ts-expect-error': 'allow-with-description', 'ts-ignore': true, 'ts-nocheck': true },
      ],
      '@typescript-eslint/no-unused-vars': [
        'error',
        { argsIgnorePattern: '^_', varsIgnorePattern: '^_', caughtErrors: 'none' },
      ],
      '@typescript-eslint/consistent-type-imports': ['error', { fixStyle: 'inline-type-imports' }],
      eqeqeq: ['error', 'smart'],
      'no-console': ['warn', { allow: ['warn', 'error'] }],
    },
  },
  {
    files: ['**/scripts/**', '**/prisma/seed.ts', 'apps/api/src/openapi-export.ts'],
    rules: { 'no-console': 'off' },
  },
  {
    // NestJS: DI đọc kiểu của tham số constructor lúc chạy, nên service phải import dạng giá trị.
    files: ['apps/api/**/*.ts'],
    rules: { '@typescript-eslint/consistent-type-imports': 'off' },
  },
  {
    files: ['apps/api/src/modules/**/*.ts'],
    rules: { 'no-restricted-imports': ['error', { patterns: apiModuleImports }] },
  },
  {
    files: ['apps/api/src/**/*.controller.ts'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          paths: [{ name: '@htx/db', message: 'Controller không truy cập DB; gọi service.' }],
          patterns: [
            ...apiModuleImports,
            {
              group: ['**/prisma/**', '**/*.repository.js'],
              message: 'Controller không gọi Prisma hay repository; đi qua service.',
            },
          ],
        },
      ],
    },
  },
  {
    files: ['apps/web/**/*.{ts,tsx}', 'apps/mobile/**/*.{ts,tsx}'],
    plugins: { 'react-hooks': reactHooks },
    languageOptions: { globals: { ...globals.browser } },
    rules: { ...reactHooks.configs.recommended.rules, ...uiRules },
  },
);
