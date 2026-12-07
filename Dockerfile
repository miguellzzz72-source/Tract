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

RUN chmod +x /usr/local/bin/tract

CMD ["tract", "start"]

EXPOSE 8080
