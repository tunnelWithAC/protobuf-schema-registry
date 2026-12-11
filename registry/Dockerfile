FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/psr-registry ./cmd/psr-registry

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/psr-registry /psr-registry
# Pre-create /data owned by nonroot so the named volume inherits writable ownership.
COPY --from=build --chown=65532:65532 /tmp /data
ENV PSR_REGISTRY_ADDR=:8080 PSR_REGISTRY_DATA_DIR=/data
EXPOSE 8080
VOLUME /data
ENTRYPOINT ["/psr-registry"]
