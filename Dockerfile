# syntax=docker/dockerfile:1
FROM golang:1.16 as build-env
WORKDIR /go/src/tract

COPY ./go.mod /go/src/tract
COPY ./go.sum /go/src/tract
RUN go mod download
RUN go mod verify
COPY . .
RUN CGO_ENABLED=0
RUN go install ./cmd

FROM gcr.io/distroless/base
COPY --from=build-env /go/bin/cmd /

ENTRYPOINT ["/cmd"]
CMD [ "server", "--config", "tract.json" ]

EXPOSE 8080