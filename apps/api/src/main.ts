import { SwaggerModule } from '@nestjs/swagger';
import { createApp } from './app.factory.js';
import { buildOpenApiDocument } from './common/openapi/document.js';
import { loadEnv } from './config/env.js';

async function bootstrap() {
  const env = loadEnv();
  const app = await createApp();
  if (env.NODE_ENV !== 'production') {
    SwaggerModule.setup('docs', app, buildOpenApiDocument(app));
  }
  await app.listen(env.API_PORT);
}
await bootstrap();
