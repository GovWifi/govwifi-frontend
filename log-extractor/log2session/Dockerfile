# syntax=docker/dockerfile:1
#
# Sidecar that watches /tmp for govwifi.rotated.<unix> files and POSTs
# post-auth session rows to the logging API.

ARG GO_VERSION=1.26

FROM golang:${GO_VERSION}-alpine AS builder

WORKDIR /src

COPY go.mod ./
COPY . .

RUN CGO_ENABLED=0 go build -o /log2session .

FROM alpine:3.22

RUN apk add --no-cache ca-certificates

COPY --from=builder /log2session /usr/sbin/log2session

ENTRYPOINT ["/usr/sbin/log2session"]
CMD ["-dir", "/tmp", "-poll", "2s"]
