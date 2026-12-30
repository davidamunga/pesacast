# A small Linux with systemd, like a rented server. Used by test-install.sh.
ARG BASE=debian:13
FROM ${BASE}
RUN if command -v apt-get >/dev/null; then \
      apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq \
        systemd systemd-sysv ca-certificates curl iproute2 sqlite3 nginx caddy docker.io ufw sudo \
        $(apt-cache show docker-compose-v2 >/dev/null 2>&1 && echo docker-compose-v2 || echo docker-compose) && \
      systemctl disable nginx caddy docker docker.socket containerd; \
    else \
      dnf install -y -q --allowerasing systemd ca-certificates curl iproute sqlite nginx util-linux shadow-utils procps-ng sudo && \
      systemctl disable nginx; \
    fi
# Nothing here needs a console, and a container has no hardware.
RUN systemctl mask getty.target console-getty.service systemd-logind.service systemd-udevd.service systemd-resolved.service >/dev/null 2>&1 || true
STOPSIGNAL SIGRTMIN+3
CMD ["/sbin/init"]
