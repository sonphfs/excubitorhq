# SPDX-License-Identifier: Apache-2.0
#
# Fake Telegram Bot API for tests. Build it from the repository root:
#   docker build -f cmd/fake-telegram/Dockerfile -t excubitor-fake-telegram .
FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -o /fake-telegram ./cmd/fake-telegram

FROM scratch
COPY --from=build /fake-telegram /fake-telegram
USER 65534:65534
EXPOSE 8081
ENTRYPOINT ["/fake-telegram", "-listen", ":8081"]
