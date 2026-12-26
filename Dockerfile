# SPDX-License-Identifier: Apache-2.0
#
# Image of the server for users. It has no shell and no package manager, and
# it builds nothing: it takes the released binary, so that the image and the
# archive of a version hold the same one. "make image" builds it on this
# machine. The image for development is dev/Dockerfile.
#
# The context holds <os>/<arch>/excubitor and the license files.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
ARG TARGETPLATFORM
COPY LICENSE NOTICE THIRD_PARTY_LICENSES /usr/share/doc/excubitor/
COPY $TARGETPLATFORM/excubitor /usr/local/bin/excubitor
# The user "nonroot" of the base image, as a number: Kubernetes cannot tell
# from a name that it is not root.
# "init" writes into the directory that is mounted here.
WORKDIR /work
USER 65532:65532
EXPOSE 8080 8082
HEALTHCHECK --interval=10s --timeout=5s --start-period=30s --retries=3 \
    CMD ["/usr/local/bin/excubitor", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/excubitor"]
CMD ["serve"]
