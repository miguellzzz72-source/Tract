# syntax=docker/dockerfile:1
FROM golang:1.20.3 as build-env
WORKDIR /go/src/tract

COPY . .

RUN go mod download
RUN go mod verify

RUN go build -o tract ./cmd/*.go

FROM gcr.io/distroless/base
COPY --from=build-env /go/src/tract/tract .
COPY ui /ui
COPY tract.json /tract.json
CMD ["./tract", "start"]

EXPOSE 8080