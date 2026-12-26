# SPDX-License-Identifier: Apache-2.0
#
# PostgreSQL with Patroni, for the reference deployment in docs/ha.md. The
# image of PostgreSQL is the one of internal/setup/compose.yaml.
FROM postgres:19.0-alpine@sha256:6b82e2d3451fb17269ec8993e3aaad8e02f8d729c8c207a0a3cb83a3e938b6b8
COPY requirements.txt /etc/patroni/
RUN apk add --no-cache python3 \
    && python3 -m venv /opt/patroni \
    && /opt/patroni/bin/pip install --no-cache-dir --require-hashes --requirement /etc/patroni/requirements.txt \
    && install --directory --owner postgres --group postgres --mode 0700 /var/lib/postgresql/patroni
COPY patroni.yaml post-init.sh /etc/patroni/
USER postgres
ENTRYPOINT []
CMD ["/opt/patroni/bin/patroni", "/etc/patroni/patroni.yaml"]
