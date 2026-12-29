# Build from the server folder: docker build -f deploy/Dockerfile .
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/pesacast-server ./cmd/pesacast-server
RUN mkdir -m 700 /out/data

# No shell and no package manager, and it does not run as root.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/pesacast-server /usr/local/bin/
COPY --from=build --chown=65532:65532 /out/data /data
ENV PESACAST_LISTEN=:8080 PESACAST_DATA_DIR=/data
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --start-period=30s CMD ["pesacast-server", "health"]
ENTRYPOINT ["pesacast-server"]
CMD ["serve"]
