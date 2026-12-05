import { SetMetadata } from '@nestjs/common';

export const IS_PUBLIC = 'isPublic';

/** Endpoint không cần đăng nhập (đăng nhập, health, trang QR công khai). */
export const Public = () => SetMetadata(IS_PUBLIC, true);
