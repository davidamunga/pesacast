#!/bin/sh
# Runs before the package is removed or updated. apt says "remove" and dnf says 0 for a real removal.
case ${1:-} in remove | 0) ;; *) exit 0 ;; esac
[ ! -f /etc/pesacast/install.conf ] || /usr/bin/pesacast before-removal ||
  echo "Some of PesaCast's settings were left behind." >&2
exit 0
