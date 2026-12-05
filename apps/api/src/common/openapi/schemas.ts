import { z } from 'zod';
import {
  ApiErrorSchema,
  CreateHouseholdSchema,
  HouseholdListSchema,
  HouseholdSchema,
  LoginRequestSchema,
  LoginResponseSchema,
  MembershipSchema,
  PublicLotSchema,
  RefreshRequestSchema,
} from '@htx/shared';

/**
 * Schema Zod (nguồn duy nhất trong @htx/shared) đưa vào OpenAPI components.
 * Thêm schema mới ở đây rồi dùng `ref('Ten')` trong decorator Swagger;
 * `pnpm api:gen` sinh lại client cho web và mobile.
 */
const REQUESTS = {
  LoginRequest: LoginRequestSchema,
  RefreshRequest: RefreshRequestSchema,
  CreateHousehold: CreateHouseholdSchema,
} satisfies Record<string, z.ZodType>;

const RESPONSES = {
  ApiError: ApiErrorSchema,
  LoginResponse: LoginResponseSchema,
  Membership: MembershipSchema,
  Household: HouseholdSchema,
  HouseholdList: HouseholdListSchema,
  PublicLot: PublicLotSchema,
} satisfies Record<string, z.ZodType>;

export type SchemaName = keyof typeof REQUESTS | keyof typeof RESPONSES;

export const ref = (name: SchemaName) => ({ $ref: `#/components/schemas/${name}` });

export function componentSchemas(): Record<string, object> {
  const out: Record<string, object> = {};
  for (const [name, schema] of Object.entries(REQUESTS)) {
    out[name] = z.toJSONSchema(schema, {
      target: 'openapi-3.0',
      io: 'input',
      unrepresentable: 'any',
    });
  }
  for (const [name, schema] of Object.entries(RESPONSES)) {
    out[name] = z.toJSONSchema(schema, {
      target: 'openapi-3.0',
      io: 'output',
      unrepresentable: 'any',
    });
  }
  return out;
}
