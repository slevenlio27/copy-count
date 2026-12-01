#!/bin/sh
# Solo al desinstalar (deb: remove; rpm: $1 = 0), no al actualizar.
case "$1" in
  remove|0)
    if [ -d /run/systemd/system ]; then
      systemctl disable --now copy-count.service || true
    fi;;
esac
exit 0
