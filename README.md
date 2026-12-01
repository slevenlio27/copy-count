# Copy Count

Cuenta cuántas copias imprimen tus impresoras, a color y en blanco y negro. Pensado para negocios pequeños y personas: una sola aplicación, sin instalar servidores ni bases de datos.

- Varias impresoras, cada una con su historial
- Lectura automática por SNMP cada 60 minutos, o captura manual de contadores
- Resumen diario por impresora (total, color, blanco y negro)
- Exportación a Excel (.xlsx) por rango de fechas
- Un solo ejecutable para Windows, macOS y Linux; datos en un archivo SQLite local
- Código abierto, licencia MIT

> Estado: versión 0.1 en desarrollo. Aún no hay instaladores.

## Uso

```
copy-count                       # panel en http://127.0.0.1:8080
copy-count -addr 0.0.0.0:8080    # accesible desde otros equipos de la red
copy-count -interval 30m         # lectura cada 30 minutos
copy-count -db /ruta/datos.db    # otra ubicación de la base de datos
```

Abre `http://127.0.0.1:8080`, agrega tus impresoras y listo. Para conectarlas, mira [docs/impresoras.md](docs/impresoras.md).

Por defecto el panel solo escucha en tu propio equipo y no tiene contraseña: no lo expongas a Internet.

## Cómo se cuentan las copias

Las impresoras guardan un contador acumulado. Copy Count lo lee periódicamente y el resumen de un día es la suma de los aumentos entre lecturas (si el contador baja, por reinicio o cambio de placa, se toma como nuevo punto de partida). Por eso las copias solo se cuentan desde la primera lectura.

## Compilar

Requiere Go 1.24+.

```
make test     # pruebas (incluyen una impresora SNMP simulada)
make build    # bin/copy-count
make cross    # Windows, macOS y Linux (amd64/arm64) en bin/
```

## English

Copy Count is a small open source tool that tracks how many pages your printers have printed (color vs. black & white), for several printers at once. It polls printers over SNMP v2c (Printer-MIB `prtMarkerLifeCount` for totals; custom OIDs for color/mono) every 60 minutes, or lets you enter counters manually. It shows a daily summary in a local web dashboard (Spanish UI) and exports to Excel. Single static Go binary, SQLite storage, MIT license. Build with `make build`; run `copy-count` and open http://127.0.0.1:8080.
