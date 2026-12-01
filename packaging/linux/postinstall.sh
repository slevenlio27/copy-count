#!/bin/sh
# Activa y arranca el servicio si hay systemd; nunca hace fallar la instalación.
if [ -d /run/systemd/system ]; then
  systemctl daemon-reload || true
  systemctl enable copy-count.service || true
  systemctl restart copy-count.service || true
  echo "Copy Count instalado. Panel en http://127.0.0.1:8080"
fi
exit 0
