# syntax=docker/dockerfile:1
#
# Builds FreeRADIUS 3.2.x + GovWifi custom module rlm_govlogger
# on Alpine 3.24 and stages the compiled artifacts.

ARG BASE=alpine:3.24
ARG FREERADIUS_URL=https://github.com/FreeRADIUS/freeradius-server/releases/download/release_3_2_2/freeradius-server-3.2.2.tar.gz
ARG GO_VERSION=1.26

# ---------------------------------------------------------------------------
# Stage 1: build log2session sidecar (watches /tmp for rotated govlogger files)
# ---------------------------------------------------------------------------
FROM golang:${GO_VERSION}-alpine AS log2session-builder

WORKDIR /src
COPY log-extractor/log2session/ ./
RUN CGO_ENABLED=0 go build -o /log2session .

# ---------------------------------------------------------------------------
# Stage 2: build FreeRadius runtime image
# ---------------------------------------------------------------------------
FROM ruby:3.4.11-alpine3.24

ARG FREERADIUS_URL

RUN apk --update --no-cache add wpa_supplicant openssl make gcc libc-dev curl talloc-dev jq g++ zlib-dev \
    openssl-dev ca-certificates linux-headers python3 py3-pip py3-wheel net-tools tmux sqlite-libs \
    sqlite sqlite-dev libxml2 curl-dev json-c-dev libmemcached-dev \
    mariadb-connector-c-dev py-watchdog

RUN wget ${FREERADIUS_URL} \
    && tar xzvf freeradius-server-3.2.2.tar.gz \
    && cd freeradius-server-3.2.2 \
    && ./configure CPPFLAGS=-DX509_V_FLAG_PARTIAL_CHAIN=1 --sysconfdir=/etc \
    && make \
    && make install \

RUN rm -rf ./freeradius-server-3.2.2

# Copy logger module and log2session sidecar to free radius
COPY --from=govlogger-builder /build/freeradius-server/build/lib/.libs/rlm_govlogger.so /usr/local/lib/
COPY --from=log2session-builder /log2session /usr/sbin/log2session

RUN chmod 755 /usr/local/lib/rlm_govlogger.so /usr/sbin/log2session


RUN rm -rf /etc/raddb/mods-enabled/* /etc/raddb/sites-enabled/* /etc/raddb/dh && \
    openssl dhparam -out /etc/raddb/dh 1024 && \
    mkdir -p /tmp/radiusd
COPY radius /etc/raddb

# ---------------------------------------------------------------------------
# Stage 3: build freeradius_exporter runtime image
# ---------------------------------------------------------------------------
RUN curl https://github.com/bvantagelimited/freeradius_exporter/releases/download/0.1.6/freeradius_exporter-0.1.6-amd64.tar.gz --location --output freeradius_exporter.tar.gz \
    && echo "38bf31e6a35e2afe0959e9f6eb90b1beb6b84e32d02448ee1005093ee322f173  freeradius_exporter.tar.gz" > checksums \
    && sha256sum -c checksums \
    && rm checksums \
    && tar -xzvf freeradius_exporter.tar.gz --strip-components=1 freeradius_exporter-0.1.6-amd64/freeradius_exporter \
    && mv freeradius_exporter /usr/sbin/freeradius_exporter \
    && chmod 755 /usr/sbin/freeradius_exporter

# ---------------------------------------------------------------------------
# Stage 4: prepare scripts, volumes and tests
# ---------------------------------------------------------------------------
COPY config_watch.py /usr/bin
COPY scripts/run*.sh scripts/db_utils.sh scripts/vars.sh /usr/bin/
RUN chmod 755 /usr/bin/*.sh

COPY api-stubs /api-stubs
WORKDIR /api-stubs
RUN bundle config force_ruby_platform true
RUN bundle install

COPY test-app /test-app
WORKDIR /test-app
RUN bundle config force_ruby_platform true
RUN bundle install

COPY healthcheck /healthcheck
WORKDIR /healthcheck
RUN bundle install

RUN rm -rf /etc/raddb/certs
VOLUME /etc/raddb/certs

# ---------------------------------------------------------------------------
# Stage 5: open ports and execute run.sh script
# ---------------------------------------------------------------------------
EXPOSE 1812/udp 1813/udp 3000 9812
CMD ["/usr/bin/run.sh"]
