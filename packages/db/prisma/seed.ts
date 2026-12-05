/**
 * Dữ liệu mẫu thống nhất cho local và staging. Chạy lại nhiều lần vẫn cho cùng kết quả.
 * Tên người, số điện thoại lấy từ design (dữ liệu giả), không phải dữ liệu thật.
 *
 * Tài khoản mẫu (mật khẩu chung: SEED_PASSWORD, mặc định Htx@2026):
 *   0900000001  Admin Mekong Green (quản trị nền tảng)
 *   0939117871  Phan Văn Lộc  — Giám đốc HTX Tân Phú
 *   0916404515  Ngô Văn Sang  — Tổ kỹ thuật HTX Tân Phú và HTX Cây Trôm
 *   0907555123  Trần Thị Mai  — Giám đốc HTX Cây Trôm
 */
import path from 'node:path';
import argon2 from 'argon2';
import { PrismaPg } from '@prisma/adapter-pg';
import { DEFAULT_PERMISSIONS, MODULES, type ModuleKey, type Position } from '@htx/shared';
import { PrismaClient } from '../src/generated/prisma/client.js';
import { SEED_IDS, SEED_PHONES } from '../src/seed-ids.js';

try {
  process.loadEnvFile(path.join(import.meta.dirname, '../../../.env'));
} catch {
  // Không có .env: dùng biến môi trường có sẵn.
}

const url = process.env.API_DATABASE_URL;
if (!url) throw new Error('Thiếu API_DATABASE_URL');
const prisma = new PrismaClient({ adapter: new PrismaPg({ connectionString: url }) });

const TAN_PHU_MODULES: ModuleKey[] = ['plan', 'diary', 'inventory', 'task', 'linking'];

async function upsertHtx(
  id: string,
  name: string,
  registrationNo: string,
  address: string,
  enabled: ModuleKey[],
) {
  await prisma.htx.upsert({
    where: { id },
    update: { name, address },
    create: { id, name, registrationNo, address },
  });
  for (const module of MODULES) {
    await prisma.htxModule.upsert({
      where: { htxId_module: { htxId: id, module } },
      update: { enabled: enabled.includes(module) },
      create: { htxId: id, module, enabled: enabled.includes(module) },
    });
  }
}

async function upsertUser(
  id: string,
  fullName: string,
  phone: string,
  passwordHash: string,
  isPlatformAdmin = false,
) {
  await prisma.user.upsert({
    where: { id },
    update: { fullName, passwordHash, failedLoginCount: 0, lockedUntil: null },
    create: { id, fullName, phone, passwordHash, isPlatformAdmin },
  });
}

async function upsertMembership(id: string, userId: string, htxId: string, position: Position) {
  await prisma.membership.upsert({
    where: { userId_htxId: { userId, htxId } },
    update: { position },
    create: { id, userId, htxId, position },
  });
  await prisma.userPermission.deleteMany({ where: { membershipId: id } });
  const perms = DEFAULT_PERMISSIONS[position];
  await prisma.userPermission.createMany({
    data: Object.entries(perms).map(([module, level]) => ({
      membershipId: id,
      module: module as ModuleKey,
      level: level ?? 'none',
    })),
  });
}

async function main() {
  const passwordHash = await argon2.hash(process.env.SEED_PASSWORD ?? 'Htx@2026', {
    type: argon2.argon2id,
  });

  await upsertHtx(
    SEED_IDS.htxCayTrom,
    'HTX Nông nghiệp Cây Trôm',
    '1501234567',
    'Tân Phú, An Giang',
    [...MODULES],
  );
  await upsertHtx(
    SEED_IDS.htxTanPhu,
    'HTX Tân Phú',
    '1501778120',
    'Ấp 1, xã Tân Phú, An Giang',
    TAN_PHU_MODULES,
  );

  await upsertUser(SEED_IDS.admin, 'Admin Mekong Green', SEED_PHONES.admin, passwordHash, true);
  await upsertUser(SEED_IDS.loc, 'Phan Văn Lộc', SEED_PHONES.loc, passwordHash);
  await upsertUser(SEED_IDS.sang, 'Ngô Văn Sang', SEED_PHONES.sang, passwordHash);
  await upsertUser(SEED_IDS.mai, 'Trần Thị Mai', SEED_PHONES.mai, passwordHash);

  await upsertMembership(
    '5a6b7c8d-0000-4000-8000-000000000001',
    SEED_IDS.loc,
    SEED_IDS.htxTanPhu,
    'director',
  );
  await upsertMembership(
    '5a6b7c8d-0000-4000-8000-000000000002',
    SEED_IDS.sang,
    SEED_IDS.htxTanPhu,
    'technician',
  );
  await upsertMembership(
    '5a6b7c8d-0000-4000-8000-000000000003',
    SEED_IDS.sang,
    SEED_IDS.htxCayTrom,
    'technician',
  );
  await upsertMembership(
    '5a6b7c8d-0000-4000-8000-000000000004',
    SEED_IDS.mai,
    SEED_IDS.htxCayTrom,
    'director',
  );

  const households = [
    {
      id: '3c4d5e6f-0000-4000-8000-000000000001',
      htxId: SEED_IDS.htxCayTrom,
      code: 'CT-001',
      headName: 'Nguyễn Văn Ba',
      landAreaHa: '2.5',
    },
    {
      id: '3c4d5e6f-0000-4000-8000-000000000002',
      htxId: SEED_IDS.htxCayTrom,
      code: 'CT-002',
      headName: 'Lê Thị Hoa',
      landAreaHa: '1.8',
    },
    {
      id: '3c4d5e6f-0000-4000-8000-000000000003',
      htxId: SEED_IDS.htxTanPhu,
      code: 'TP-001',
      headName: 'Võ Văn Tư',
      landAreaHa: '3.2',
    },
  ];
  for (const h of households) {
    await prisma.household.upsert({
      where: { id: h.id },
      update: {},
      create: { ...h, address: 'Tân Phú, An Giang' },
    });
  }

  console.log('Seed xong: 2 HTX, 4 tài khoản, 3 nông hộ.');
}

main()
  .catch((err: unknown) => {
    console.error(err);
    process.exitCode = 1;
  })
  .finally(() => prisma.$disconnect());
