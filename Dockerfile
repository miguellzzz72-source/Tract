RUN go build -o tract ./cmd/*.go

FROM gcr.io/distroless/base
COPY --from=build-env /go/src/tract/tract .


CMD ["./tract", "start"]

EXPOSE 8080