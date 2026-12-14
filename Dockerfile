# syntax=docker/dockerfile:1

# Compile on the runner architecture. HarfBuzz links statically through cgo, and
# the pinned zig cross-compiles it with musl for TARGETOS/TARGETARCH.
FROM --platform=$BUILDPLATFORM golang:1.27.1-bookworm AS build

WORKDIR /src

RUN apt-get update \
    && apt-get install -y --no-install-recommends xz-utils \
    && rm -rf /var/lib/apt/lists/*

RUN --mount=type=bind,source=.github/scripts/install-zig.sh,target=/tmp/install-zig.sh \
    bash /tmp/install-zig.sh /opt/zig
ENV PATH=/opt/zig:$PATH

# Keep module downloads cached when only application code changes.
COPY go.mod go.sum ./

RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .

ARG TARGETOS
ARG TARGETARCH

# Release builds pass the same version and commit used for the archives.
ARG VERSION=dev
ARG COMMIT=unknown

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/root/.cache/zig \
    case "$TARGETARCH" in \
        amd64) zigarch=x86_64 ;; \
        arm64) zigarch=aarch64 ;; \
        *) echo "unsupported TARGETARCH $TARGETARCH" >&2; exit 1 ;; \
    esac \
    && CGO_ENABLED=1 \
    CC="zig cc -target $zigarch-linux-musl" \
    CXX="zig c++ -target $zigarch-linux-musl" \
    GOOS=$TARGETOS \
    GOARCH=$TARGETARCH \
    GOAMD64=v1 \
    go build \
        -trimpath \
        -ldflags="-s -w -buildid= -linkmode external -extldflags '-static -Wl,--strip-all' \
            -X github.com/tomasweigenast/pdfgen/internal/pdf/metadata.Version=$VERSION \
            -X main.commit=$COMMIT" \
        -o /out/pdfgen \
        ./cmd/pdfgen

# Fonts and CA certificates are data files, so this stage can also run natively.
FROM --platform=$BUILDPLATFORM debian:13-slim AS assets

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        fonts-dejavu-core \
    && rm -rf /var/lib/apt/lists/*

# The runtime only needs the static binary, fonts and certificates.
FROM gcr.io/distroless/static-debian13:nonroot

COPY --from=build /out/pdfgen /usr/local/bin/pdfgen

COPY --from=assets \
    /etc/ssl/certs/ca-certificates.crt \
    /etc/ssl/certs/ca-certificates.crt

COPY --from=assets \
    /usr/share/fonts/truetype/dejavu \
    /usr/share/fonts/truetype/dejavu

# Retain the font license and the notices for bundled dictionaries.
COPY --from=assets \
    /usr/share/doc/fonts-dejavu-core \
    /usr/share/doc/third-party/fonts-dejavu-core

COPY LICENSE NOTICE /usr/share/doc/pdfgen/

COPY internal/text/hyphen/dictionaries/ /usr/share/doc/third-party/hyphenation/

COPY seadict/LICENSE /usr/share/doc/third-party/seadict/LICENSE

# Font discovery writes a cache; the non-root user can write under /tmp.
ENV XDG_CACHE_HOME=/tmp/pdfgen-cache

USER 65532:65532
WORKDIR /work

ENTRYPOINT ["/usr/local/bin/pdfgen"]
CMD ["--help"]
