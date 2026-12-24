# SPDX-License-Identifier: Apache-2.0
#
# Server image for development only; compose.yaml builds it. It has no
# version, signature or license texts, so do not publish it.
FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -buildvcs=false -o /excubitor ./cmd/excubitor

FROM scratch
# To reach the real Telegram.
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /excubitor /excubitor
USER 65534:65534
ENTRYPOINT ["/excubitor"]
