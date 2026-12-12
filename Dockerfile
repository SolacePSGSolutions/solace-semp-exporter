# solace-semp-exporter image. Built by `./scripts/dev.sh image` and, for
# linux/amd64 and linux/arm64, by the release workflow. Both pass VERSION and
# COMMIT, because the build context carries no git history.
#
# Bumping Go: change go.mod's toolchain line and this base image together
# (GOTOOLCHAIN=local makes a mismatch fail the build instead of downloading).
# The build stage runs natively and cross-compiles for the target platform.
# Tests are not run here: the gates (`./scripts/dev.sh all cov scan`) own them.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS builder
LABEL builder=true

ARG TARGETOS
ARG TARGETARCH
ENV CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS=-trimpath

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

# Declared after the dependency layer on purpose: COMMIT changes on every commit, and an ARG referenced by a RUN is
# part of that layer's cache key. The defaults keep a plain `docker build` honest; the dev scripts and the release
# workflow pass real values.
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=

# internal/version backs the solace_exporter_build_info metric and --version; prometheus/common/version backs the
# "Build context" startup log line. Both are fed from the same three stamps so they can never disagree. The stamps
# reach the linker as arguments, so each is held to a plain charset first.
RUN set -eu; \
    BUILD_DATE="${BUILD_DATE:-$(date -u +%Y-%m-%d)}"; \
    for stamp in "$VERSION" "$COMMIT" "$BUILD_DATE"; do \
      case "$stamp" in \
        ""|*[!A-Za-z0-9._+-]*) echo "VERSION, COMMIT and BUILD_DATE must match [A-Za-z0-9._+-]+ (got '$stamp')" >&2; exit 1 ;; \
      esac; \
    done; \
    V=solace_semp_exporter/internal/version; \
    P=github.com/prometheus/common/version; \
    LDFLAGS="-s -w"; \
    LDFLAGS="$LDFLAGS -X $V.Version=$VERSION -X $V.Commit=$COMMIT -X $V.BuildDate=$BUILD_DATE"; \
    LDFLAGS="$LDFLAGS -X $P.Version=$VERSION -X $P.Revision=$COMMIT -X $P.BuildDate=$BUILD_DATE"; \
    GOOS="${TARGETOS:-linux}" GOARCH="${TARGETARCH:-$(go env GOHOSTARCH)}" \
      go build -ldflags "$LDFLAGS" -o /out/solace-semp-exporter ./cmd/solace-semp-exporter


FROM scratch
LABEL maintainer="https://github.com/SolacePSGSolutions/solace-semp-exporter"

EXPOSE 9628
ENTRYPOINT [ "/solace-semp-exporter", "--config-file=/etc/solace/solace-semp-exporter.ini" ]
CMD [ ]

COPY configs/solace-semp-exporter.ini /etc/solace/solace-semp-exporter.ini

# The CA bundle ships with the pinned base image, so nothing is fetched at build time.
COPY --from=builder /etc/passwd /etc/passwd
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt

COPY --from=builder /out/solace-semp-exporter /solace-semp-exporter

# nobody: the exporter needs no privileges, and 9628 is not a privileged port. Mounted config, certificate and
# key files must be readable by this uid.
USER 65534:65534
