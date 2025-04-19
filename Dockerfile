# syntax=docker/dockerfile:1
FROM golang:1.20.3 as build-env
WORKDIR /go/src/tract

COPY . .

RUN go mod download
RUN go mod verify

RUN go build -o tract ./cmd/*.go

FROM alpine:3.15
# Install pg_dump
RUN apk add --no-cache postgresql-client

COPY --from=build-env /go/src/tract/tract .

CMD ["./tract", "start"]
EXPOSE 8080