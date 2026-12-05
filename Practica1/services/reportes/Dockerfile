FROM node:22-alpine AS build

WORKDIR /app
COPY services/reportes/package*.json ./
RUN npm ci

COPY services/reportes/ ./
COPY proto/catalogo.proto /app/proto/catalogo.proto
RUN npm run build

FROM node:22-alpine

WORKDIR /app
ENV NODE_ENV=production
ENV REPORTES_PROTO_PATH=/app/proto/catalogo.proto

COPY services/reportes/package*.json ./
RUN npm ci --omit=dev && addgroup -S app && adduser -S -G app app
COPY --from=build /app/dist ./dist
COPY --from=build /app/proto/catalogo.proto ./proto/catalogo.proto

USER app
EXPOSE 8081
CMD ["node", "dist/src/index.js"]
