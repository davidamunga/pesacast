# Build from the top folder: docker build -f server/deploy/Dockerfile .
FROM --platform=$BUILDPLATFORM node:24-alpine AS pages
WORKDIR /src
RUN corepack enable
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY server/package.json server/
RUN pnpm install --frozen-lockfile --ignore-scripts --filter pesacast-server
COPY server/ui server/ui
RUN pnpm --filter pesacast-server build:ui

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/cmd cmd
COPY server/internal internal
COPY server/ui/ui.go ui/
COPY --from=pages /src/server/ui/dist ui/dist
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/pesacast-server ./cmd/pesacast-server
RUN mkdir -m 700 /out/data

# Only the program, for the installer: docker build --target program --output type=local,dest=out
FROM scratch AS program
COPY --from=build /out/pesacast-server /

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
