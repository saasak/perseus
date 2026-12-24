FROM node:26.13.1-bookworm-slim@sha256:0042e17d232a87a2cd485be1da7900fca4d10a4ad11b29e9285da1d2e54798c9 AS build
WORKDIR /app
COPY package*.json ./
RUN npm ci
COPY vite.config.js admin.js health.js ./
COPY src src
RUN npm run build && npm prune --omit=dev

FROM node:26.13.1-bookworm-slim@sha256:0042e17d232a87a2cd485be1da7900fca4d10a4ad11b29e9285da1d2e54798c9
WORKDIR /app
COPY --from=build /app /app
RUN chmod -R a+rX /app && mkdir /data && chown node:node /data
ENV PK_DATABASE=/data/iam.sqlite BODY_SIZE_LIMIT=16K
USER node
CMD ["node","build"]
