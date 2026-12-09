FROM --platform=$BUILDPLATFORM golang:1.27-alpine3.24@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build

ARG MEDIAMTX_TAG=v1.21.4
ARG MEDIAMTX_COMMIT=e65f9411a56b19076a0dfde1fb4a59414bdf642c
ARG VERSION=v1.21.4-gocleverorg.6
ARG TARGETOS
ARG TARGETARCH

RUN apk add --no-cache git

WORKDIR /src

RUN git clone --quiet --depth 1 --branch "${MEDIAMTX_TAG}" https://github.com/bluenviron/mediamtx.git . \
    && test "$(git rev-parse HEAD)" = "${MEDIAMTX_COMMIT}"

RUN go mod download

COPY *.patch /patches/

RUN git apply /patches/*.patch

RUN go generate ./... && printf "%s" "${VERSION}" > internal/core/VERSION

RUN CGO_ENABLED=0 GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" go build -trimpath -o /out/mediamtx .

FROM scratch

COPY --from=build /out/mediamtx /mediamtx

ENTRYPOINT ["/mediamtx"]
