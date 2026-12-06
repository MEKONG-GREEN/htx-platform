# Build: docker build -f infra/docker/worker.Dockerfile -t htx-worker .
FROM node:22-slim AS base
ENV PNPM_HOME=/pnpm PATH=/pnpm:$PATH COREPACK_ENABLE_DOWNLOAD_PROMPT=0
RUN corepack enable && corepack prepare pnpm@10.28.0 --activate
WORKDIR /repo

FROM base AS build
COPY . .
RUN pnpm install --frozen-lockfile --filter "@htx/worker..."
RUN pnpm --filter "@htx/worker..." run build
RUN pnpm --filter @htx/worker deploy --prod --legacy /out && cp -r apps/worker/dist /out/dist

FROM node:22-slim AS runtime
ENV NODE_ENV=production
WORKDIR /app
COPY --from=build /out .
USER node
CMD ["node", "dist/main.js"]
