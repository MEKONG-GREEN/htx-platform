/**
 * Tạo tài khoản quản trị nền tảng đầu tiên trên DB trống (staging/production).
 * Chạy lại an toàn: số điện thoại đã có thì không đổi gì (không ghi đè mật khẩu).
 *
 *   BOOTSTRAP_ADMIN_PHONE=09xxxxxxxx BOOTSTRAP_ADMIN_PASSWORD=... pnpm db:bootstrap-admin
 */
import { randomUUID } from 'node:crypto';
import path from 'node:path';
import argon2 from 'argon2';
import { PrismaPg } from '@prisma/adapter-pg';
import { PhoneSchema } from '@htx/shared';
import { PrismaClient } from '../src/generated/prisma/client.js';

try {
  process.loadEnvFile(path.join(import.meta.dirname, '../../../.env'));
} catch {
  // Không có .env: dùng biến môi trường có sẵn.
}

const say = (msg: string) => process.stdout.write(`${msg}\n`);

const url = process.env.API_DATABASE_URL;
const phoneInput = process.env.BOOTSTRAP_ADMIN_PHONE;
const password = process.env.BOOTSTRAP_ADMIN_PASSWORD;
const fullName = process.env.BOOTSTRAP_ADMIN_NAME ?? 'Admin Mekong Green';

if (!url) throw new Error('Thiếu API_DATABASE_URL');
if (!phoneInput || !password) {
  say('Bỏ qua: chưa đặt BOOTSTRAP_ADMIN_PHONE và BOOTSTRAP_ADMIN_PASSWORD.');
  process.exit(0);
}
if (password.length < 10) throw new Error('BOOTSTRAP_ADMIN_PASSWORD cần ít nhất 10 ký tự');
const phone = PhoneSchema.parse(phoneInput);

const prisma = new PrismaClient({ adapter: new PrismaPg({ connectionString: url }) });

try {
  const existing = await prisma.user.findUnique({ where: { phone } });
  if (existing) {
    say('Tài khoản admin đã có, không thay đổi.');
  } else {
    await prisma.user.create({
      data: {
        id: randomUUID(),
        fullName,
        phone,
        passwordHash: await argon2.hash(password, { type: argon2.argon2id }),
        isPlatformAdmin: true,
      },
    });
    say('Đã tạo tài khoản admin.');
  }
} finally {
  await prisma.$disconnect();
}
