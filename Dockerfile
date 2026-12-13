# syntax=docker/dockerfile:1.7

ARG NODE_VERSION=22
ARG GO_VERSION=1.27
ARG ALPINE_VERSION=3.21

# Stage 1: Build the React + Vite SPA for same-origin embedded serving
FROM node:${NODE_VERSION}-alpine AS frontend-builder
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
ARG RELEASE_API_BASE_URL=/
ENV VITE_API_BASE_URL=${RELEASE_API_BASE_URL}
RUN npm run build

# Stage 2: Build the single self-contained Go binary with embedded UI (-tags embed_ui)
FROM golang:${GO_VERSION}-alpine AS backend-builder
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend-builder /src/frontend/dist/ ./internal/webui/dist/

ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown
RUN CGO_ENABLED=0 GOOS=linux go build \
    -tags embed_ui \
    -trimpath \
    -ldflags="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildDate=${BUILD_DATE}" \
    -o /out/elgo-lms ./cmd/server

# Stage 3: Minimal non-root runtime image (readOnlyRootFilesystem friendly)
FROM alpine:${ALPINE_VERSION} AS runtime
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -g 10001 -S elgo \
    && adduser -u 10001 -S -G elgo -h /var/lib/elgo-lms -s /sbin/nologin elgo \
    && install -d -o elgo -g elgo -m 0750 /var/lib/elgo-lms

COPY --from=backend-builder /out/elgo-lms /usr/local/bin/elgo-lms

ENV APP_ENV=production \
    APP_PORT=8080 \
    ELGO_RUNTIME=container

WORKDIR /var/lib/elgo-lms
USER 10001:10001
EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:${APP_PORT:-8080}/healthz >/dev/null 2>&1 || exit 1

# Supports both normal serving (`elgo-lms`) and Kubernetes migration jobs
# (`elgo-lms migrate up` / `elgo-lms migrate status`).
ENTRYPOINT ["/usr/local/bin/elgo-lms"]
