# Builds the admin panel, embeds it in the Go binary, and ships one small static image.

FROM node:22-bookworm-slim AS admin
WORKDIR /src/admin
COPY admin/package.json admin/package-lock.json ./
RUN npm ci
COPY admin/ ./
RUN mkdir -p ../backend/web/dist && npm run build

FROM golang:1.26-alpine AS backend
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=admin /src/backend/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/grt-cms ./cmd/grt-cms \
 && mkdir -p /out/data/media

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=backend /out/grt-cms /usr/local/bin/grt-cms
COPY --from=backend --chown=65532:65532 /out/data /data
ENV CMS_ADDR=:8080 \
    CMS_DB_PATH=/data/cms.db \
    LOCAL_MEDIA_DIR=/data/media
VOLUME /data
EXPOSE 8080
USER nonroot
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/usr/local/bin/grt-cms", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/grt-cms"]
CMD ["serve"]
