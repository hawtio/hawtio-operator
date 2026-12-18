FROM registry.redhat.io/rhel9/go-toolset:1.27 AS builder

ARG HAWTIO_ONLINE_VERSION=latest
ARG HAWTIO_ONLINE_IMAGE_NAME=quay.io/hawtio/online
ARG HAWTIO_ONLINE_GATEWAY_VERSION=latest
ARG HAWTIO_ONLINE_GATEWAY_IMAGE_NAME=quay.io/hawtio/online-gateway
ARG HAWTIO_OPERATOR_VERSION=latest

ENV IMAGE_VERSION_FLAG="-X main.ImageVersion=${HAWTIO_ONLINE_VERSION}"
ENV IMAGE_REPOSITORY_FLAG="-X main.ImageRepository=${HAWTIO_ONLINE_IMAGE_NAME}"
ENV GATEWAY_IMAGE_VERSION_FLAG="-X main.GatewayImageVersion=${HAWTIO_ONLINE_GATEWAY_VERSION}"
ENV GATEWAY_IMAGE_REPOSITORY_FLAG="-X main.GatewayImageRepository=${HAWTIO_ONLINE_GATEWAY_IMAGE_NAME}"
ENV HAWTIO_OPERATOR_VERSION_FLAG="-X main.OperatorVersion=${HAWTIO_OPERATOR_VERSION}"

ENV GOLDFLAGS="${IMAGE_VERSION_FLAG} ${IMAGE_REPOSITORY_FLAG} ${GATEWAY_IMAGE_VERSION_FLAG} ${GATEWAY_IMAGE_REPOSITORY_FLAG} ${HAWTIO_OPERATOR_VERSION_FLAG}"

USER root

#
# Install tools for building
#
RUN dnf --disableplugin=subscription-manager install -y make && dnf clean all

WORKDIR /hawtio-operator

COPY . .

RUN GOLDFLAGS=${GOLDFLAGS} CI_BUILD=true make build

FROM registry.redhat.io/ubi9-minimal:latest

#
# Perform an upgrade of all packages to ensure
# any outstanding packages are updates from the
# base images.
# Then step in and remove any extra stuff not
# needed by the container, eg. man files, that
# dnf likes to bring in.
#
RUN microdnf upgrade -y && \
  microdnf clean all && \
  rm -rf /var/cache/yum \
           /var/cache/dnf \
           /var/lib/rpm/__db* \
           /var/log/dnf* \
           /var/log/yum* \
           /var/tmp/* \
           /tmp/* \
           /usr/share/doc/* \
           /usr/share/man/* \
           /usr/share/info/* \
           /usr/lib/.build-id/* \
           /usr/lib/locale/*

USER 998

COPY --from=builder /hawtio-operator/hawtio-operator /usr/local/bin/hawtio-operator

COPY --from=builder /hawtio-operator/config /config
