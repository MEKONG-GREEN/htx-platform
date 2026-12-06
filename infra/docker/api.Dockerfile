# Build: docker build -f infra/docker/api.Dockerfile -t htx-api .
# Migration không chạy trong image này: dùng image tools (tools.Dockerfile).
FROM node:22-slim AS base
ENV PNPM_HOME=/pnpm PATH=/pnpm:$PATH COREPACK_ENABLE_DOWNLOAD_PROMPT=0
RUN corepack enable && corepack prepare pnpm@10.28.0 --activate
WORKDIR /repo

FROM base AS build
COPY . .
RUN pnpm install --frozen-lockfile --filter "@htx/api..."
RUN pnpm --filter "@htx/api..." run build
RUN pnpm --filter @htx/api deploy --prod --legacy /out && cp -r apps/api/dist /out/dist

FROM node:22-slim AS runtime
ENV NODE_ENV=production API_PORT=4000
WORKDIR /app
COPY --from=build /out .
USER node
EXPOSE 4000
HEALTHCHECK --interval=15s --timeout=5s --start-period=20s --retries=5 \
  CMD node -e "fetch('http://localhost:4000/health').then(r=>process.exit(r.ok?0:1)).catch(()=>process.exit(1))"
CMD ["node", "dist/main.js"]
