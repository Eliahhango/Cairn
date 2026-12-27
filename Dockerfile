# syntax=docker/dockerfile:1

FROM node:24-bookworm-slim AS frontend
WORKDIR /src/web
COPY web/package.json ./
RUN npm install --no-audit --no-fund
COPY web/ ./
RUN NEXT_EXPORT=1 npx next build --webpack

FROM golang:1.26-bookworm AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/web/out ./webui/dist
RUN CGO_ENABLED=0 go build -trimpath -o /out/cairn ./cmd/cairn

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/* \
    && useradd --system --uid 10001 --home-dir /data --shell /usr/sbin/nologin cairn \
    && mkdir -p /data && chown cairn:cairn /data
COPY --from=backend /out/cairn /usr/local/bin/cairn
USER cairn
ENV CAIRN_BASE_DIR=/data
ENV CAIRN_LISTEN_ADDR=0.0.0.0:8790
VOLUME ["/data"]
EXPOSE 8790
ENTRYPOINT ["/usr/local/bin/cairn"]
