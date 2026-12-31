# The console is a static build, the same for every platform.
FROM --platform=$BUILDPLATFORM node:22-alpine as console-env
WORKDIR /console

COPY console/package.json console/package-lock.json ./
RUN npm ci --no-audit --no-fund

COPY console ./
RUN npm run build

FROM golang:1.25-alpine as build-env
WORKDIR /go/src/tract

COPY . .

RUN go build -o /tract ./cmd/*.go

FROM debian:bookworm-slim

# Install pg_dump version 16
RUN apt-get update && apt-get install -y wget gnupg2 lsb-release && \
    echo "deb http://apt.postgresql.org/pub/repos/apt $(lsb_release -cs)-pgdg main" > /etc/apt/sources.list.d/pgdg.list && \
    wget --quiet -O - https://www.postgresql.org/media/keys/ACCC4CF8.asc | apt-key add - && \
    apt-get update && \
    apt-get install -y postgresql-client-16 && \
    rm -rf /var/lib/apt/lists/*

COPY --from=build-env /tract /usr/local/bin/tract

# For platforms that run a single container: the server and the worker together.
COPY scripts/tract-tudo.sh /usr/local/bin/tract-tudo

RUN chmod +x /usr/local/bin/tract /usr/local/bin/tract-tudo

# Served at /app.
COPY --from=console-env /console/dist /usr/local/share/tract/console
ENV TRACT_CONSOLE_DIR=/usr/local/share/tract/console

CMD ["tract", "start"]

# API (5001) and worker monitoring (5004). With server.ssl enabled, ACME also
# needs 80/443 reachable from the internet; publish those separately.
EXPOSE 5001 5004
