# Copy Count

Cuenta cuántas copias imprimen tus impresoras, a color y en blanco y negro. Pensado para negocios pequeños y personas: una sola aplicación, sin instalar servidores ni bases de datos.

- Varias impresoras, cada una con su historial
- Lectura automática por SNMP cada 60 minutos, o captura manual de contadores
- Búsqueda de impresoras en la red local (botón «Buscar impresoras») y alta con un clic
- Resumen diario por impresora (total, color, blanco y negro)
- Estadísticas con gráficos (copias por día, semana o mes; comparación entre impresoras; color vs. blanco y negro), sin conexión a internet
- Panel con barra de navegación fija arriba (Resumen, Estadísticas, Impresoras, Costos, Alertas, Reportes, Ajustes), modo claro/oscuro automático y cifras tipo cuentakilómetros
- Costos: precio por copia a color y en blanco y negro (global o por impresora), costo por impresora y mes en el panel y en el Excel
- Alertas en el panel: límites de copias por impresora (día o mes) y aviso cuando una impresora deja de responder
- Resumen diario por correo (SMTP configurable) y exportes programados a Excel en una carpeta
- Avisos de tóner/tinta bajos por Telegram (bot), webhook genérico (Slack, Discord, ntfy, Home Assistant, o WhatsApp vía Make/Zapier/n8n) y correo, con botón de prueba en Ajustes
- Nivel de tinta/tóner por SNMP (Printer-MIB) con aviso de nivel bajo y de caja de residuos casi llena
- Reportes por usuario, departamento e impresora a partir del registro de impresión (CUPS page_log o CSV de Windows)
- Generador de perfiles: `copy-count profile -walk volcado.txt` o desde el panel crea el perfil de tu impresora desde un snmpwalk para compartirlo
- Copias de seguridad: botón en el panel y comandos `backup`, `verify` y `restore` con comprobación de integridad; copia automática antes de actualizar la base
- Variante con icono en la bandeja del sistema (`copy-count-tray`, Windows y Linux) con acceso directo al panel
- Panel en español, inglés, portugués y francés (detecta el idioma del navegador; selector en el panel); estructura lista para más idiomas
- Acceso con usuario y contraseña (Argon2id, sesiones seguras, roles administrador y solo consulta); en uso local se puede seguir sin contraseña
- Exportación a Excel (.xlsx) por rango de fechas
- Un solo ejecutable para Windows, macOS y Linux; datos en un archivo SQLite local
- Código abierto, licencia MIT

> Estado: versión 0.4.0. Consulta la [guía de usuario](docs/guia-usuario.md) para instalar y empezar.

## Instalación

1. Descarga el ejecutable para tu sistema desde la página de [Releases](https://github.com/slevenlio27/copy-count/releases).
2. Ejecútalo desde una terminal (en Windows, abre PowerShell o el símbolo del sistema en la carpeta del archivo).
3. Abre `http://127.0.0.1:8080` en tu navegador.

Si prefieres compilarlo tú mismo, consulta [Compilar](#compilar).

## Uso

```
copy-count                       # panel en http://127.0.0.1:8080
copy-count -addr 0.0.0.0:8080    # accesible desde otros equipos de la red
copy-count -interval 30m         # lectura cada 30 minutos
copy-count -db /ruta/datos.db    # otra ubicación de la base de datos
copy-count -version              # muestra la versión
```

Abre el panel, agrega tus impresoras y listo. Para conectarlas por SNMP o para captura manual, mira [docs/impresoras.md](docs/impresoras.md). Si tu modelo ya está probado, revisa [la lista de compatibilidad](docs/compatibilidad.md).

Por defecto el panel solo escucha en tu propio equipo y **no tiene contraseña**: no lo expongas a Internet.

Con **Reportes → Recibos por cliente** (o `copy-count receipt`) generas un recibo en PDF por cliente según sus copias a color y en blanco y negro; ver la [guía de usuario](docs/guia-usuario.md).

## Actualizaciones

Copy Count consulta en GitHub si hay una versión nueva y lo avisa en la barra superior. En **Ajustes → Actualizaciones** un administrador puede instalarla con un clic: se descarga el archivo oficial de su sistema, se verifica su suma SHA-256 (`checksums.txt` del release), se reemplaza el programa y se reinicia; los datos no se tocan. Se puede desactivar la búsqueda automática en esa misma sección. Si el programa está instalado en una carpeta sin permiso de escritura (por ejemplo, el paquete .deb/.rpm como servicio), el panel lo indica y hay que actualizar con el paquete nuevo.

## Cómo se cuentan las copias

Las impresoras guardan un contador acumulado. Copy Count lo lee periódicamente y el resumen de un día es la suma de los aumentos entre lecturas. Si el contador baja (por reinicio o cambio de placa), esa lectura se toma como nuevo punto de partida. Por eso las copias solo se cuentan desde la primera lectura, que siempre marca 0.

## Compilar

Requiere Go 1.24 o superior.

```
make test     # pruebas (incluyen una impresora SNMP simulada)
make build    # bin/copy-count
make cross    # Windows, macOS y Linux (amd64/arm64) en bin/
```

## Contribuir

Agradecemos ayuda con código, documentación y, sobre todo, con la **compatibilidad de impresoras**: si verificas los OID de color o blanco y negro de tu modelo, abre un issue con la plantilla correspondiente. Lee [CONTRIBUTING.md](CONTRIBUTING.md) y el [código de conducta](CODE_OF_CONDUCT.md).

## Documentación

- [Guía de usuario](docs/guia-usuario.md)
- [Cómo conectar tu impresora](docs/impresoras.md)
- [Usar el panel desde el celular (app instalable)](docs/acceso-movil.md)
- [Compatibilidad de impresoras](docs/compatibilidad.md)
- [Perfiles de la comunidad (generar y compartir)](docs/perfiles-comunitarios.md)
- [Contribuir](CONTRIBUTING.md)

## English

Copy Count is a small open source tool that tracks how many pages your printers have printed (color vs. black and white), for several printers at once.

- It polls printers over SNMP v2c every 60 minutes (Printer-MIB `prtMarkerLifeCount` for the total; custom OIDs for color and black and white), or lets you enter the counters manually.
- It can scan your local network (private ranges only, SNMP sweep plus mDNS) and add the printers it finds in one click.
- It draws statistics charts (per day/week/month, per-printer comparison, color vs. B/W) with plain inline SVG, so it works offline.
- It computes costs from a per-copy price (color and B/W, global or per printer), shown per printer and month in the dashboard and the Excel export.
- It shows alerts in the dashboard: per-printer copy limits (daily/monthly, warning at 80 %) and printers that stopped answering SNMP.
- It can email a daily summary (configurable SMTP, optional Excel attachment) and save scheduled Excel exports to a folder.
- It reads ink/toner levels over SNMP (Printer-MIB `prtMarkerSupplies`) and warns when they are low or a waste container is nearly full.
- It reports pages printed per user, department and printer by importing print logs (CUPS `page_log`, or a CSV such as a Windows event-log export; `copy-count import` for cron).
- It backs up and restores the database (panel button and `backup`/`verify`/`restore` commands, integrity-checked), and copies the file automatically before a schema upgrade.
- It ships an optional `copy-count-tray` binary (Windows and Linux; macOS would need CGO) with a system tray icon that opens the dashboard.
- The dashboard is available in Spanish, English, Portuguese and French (browser language detection, in-page selector); more languages are just a JSON file.
- It asks for an administrator account on first run (Argon2id hashes, HttpOnly/SameSite sessions, login lockout, admin and read-only roles); local-only use can opt out of the password.
- It shows a daily summary in a local web dashboard and exports to Excel.
- It is a single Go binary with SQLite storage, licensed under MIT.

**Install:** download the binary for your system from [Releases](https://github.com/slevenlio27/copy-count/releases) and run `copy-count`, then open http://127.0.0.1:8080. To build from source, install Go 1.24+ and run `make build`.

**Try it without a printer:** run `copy-count mock` in one terminal and follow the steps in [docs/impresoras.md](docs/impresoras.md#probar-sin-impresora).

**Security:** the dashboard has no password and listens only on `127.0.0.1` by default. Do not expose it to the Internet.

**Contributing:** see [CONTRIBUTING.md](CONTRIBUTING.md). Verified OIDs for printer models are especially welcome; see [docs/compatibilidad.md](docs/compatibilidad.md).

Full documentation is in Spanish; the dashboard itself is translated (see [CONTRIBUTING.md](CONTRIBUTING.md#traducciones) to add a language).

Updates: the panel checks GitHub for new releases, shows a banner, and an admin can install the new version from **Settings → Updates** (the official archive is downloaded, verified against `checksums.txt` with SHA-256, swapped in, and Copy Count restarts). Automatic checking can be turned off there.

## Licencia

[MIT](LICENSE)
