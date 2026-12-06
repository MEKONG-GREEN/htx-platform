# Image chạy việc một lần trên server: migration, seed, tạo admin đầu tiên.
#   docker compose run --rm tools pnpm --filter @htx/db migrate:deploy
FROM node:22-slim AS base
ENV PNPM_HOME=/pnpm PATH=/pnpm:$PATH COREPACK_ENABLE_DOWNLOAD_PROMPT=0
RUN corepack enable && corepack prepare pnpm@10.28.0 --activate
WORKDIR /repo
COPY . .
RUN pnpm install --frozen-lockfile --filter "@htx/db..."
RUN pnpm --filter "@htx/db..." run build
ENV NODE_ENV=production
CMD ["pnpm", "--filter", "@htx/db", "migrate:deploy"]
