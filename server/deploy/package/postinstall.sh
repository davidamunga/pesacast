#!/bin/sh
# Runs after the package is installed or updated. It never fails, or apt would call the package broken.
case ${1:-} in abort-*) exit 0 ;; esac
sudo=${SUDO_USER:+sudo }
if [ -f /etc/pesacast/install.conf ]; then
  /usr/bin/pesacast after-package || echo "PesaCast did not restart. See: ${sudo}pesacast status" >&2
else
  echo "Next, with your own address: ${sudo}pesacast install pay.example.co.ke"
fi
exit 0
