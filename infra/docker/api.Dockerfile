# Build: docker build -f infra/docker/api.Dockerfile -t htx-api .
# Migration không chạy trong image này: workflow deploy chạy `pnpm db:deploy` trước khi bật image mới.
FROM node:22-slim AS base
ENV PNPM_HOME=/pnpm PATH=/pnpm:$PATH
RUN corepack enable
WORKDIR /repo

FROM base AS build
COPY . .
RUN pnpm install --frozen-lockfile
RUN pnpm turbo run build --filter=@htx/api...
RUN pnpm --filter @htx/api deploy --prod --legacy /out \
 && cp -r apps/api/dist /out/dist

FROM node:22-slim AS runtime
ENV NODE_ENV=production
WORKDIR /app
COPY --from=build /out .
USER node
EXPOSE 4000
CMD ["node", "dist/main.js"]
