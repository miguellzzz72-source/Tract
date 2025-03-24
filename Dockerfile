# syntax=docker/dockerfile:1
FROM golang:1.20.3 as build-env
WORKDIR /go/src/tract

COPY . .
RUN CGO_ENABLED=0 go build -o tract ./cmd/*.go

FROM gcr.io/distroless/base
COPY --from=build-env /go/src/tract/tract .

EXPOSE 5001
CMD ["./tract", "start"]