/**
 * Ghi OpenAPI spec ra packages/api-client/openapi.json để Orval sinh client.
 * Chạy qua `pnpm api:gen` ở gốc repo. Không cần DB.
 */
import { writeFileSync } from 'node:fs';
import path from 'node:path';
import { createApp } from './app.factory.js';
import { buildOpenApiDocument } from './common/openapi/document.js';

const app = await createApp();
const doc = buildOpenApiDocument(app);
const out = path.join(import.meta.dirname, '../../../packages/api-client/openapi.json');
writeFileSync(out, `${JSON.stringify(doc, null, 2)}\n`);
await app.close();
console.log(`Đã ghi ${out}`);
