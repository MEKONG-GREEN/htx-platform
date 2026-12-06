import { SwaggerModule } from '@nestjs/swagger';
import { createApp } from './app.factory.js';
import { buildOpenApiDocument } from './common/openapi/document.js';
import { loadEnv } from './config/env.js';

async function bootstrap() {
  const env = loadEnv();
  const app = await createApp();
  const docsEnabled = env.API_ENABLE_DOCS
    ? env.API_ENABLE_DOCS === 'true'
    : env.NODE_ENV !== 'production';
  if (docsEnabled) {
    SwaggerModule.setup('docs', app, buildOpenApiDocument(app));
  }
  await app.listen(env.API_PORT);
}
await bootstrap();
