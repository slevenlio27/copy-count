# Changelog

Todos los cambios notables de Copy Count se documentan aquí.
El formato sigue [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/) y el proyecto usa [versionado semántico](https://semver.org/lang/es/).

## [0.4.0]

### Añadido
- **Cuotas de copias** por usuario o departamento, con avisos al 80 % y al 100 % (PR #19). Las cuotas cuentan páginas totales: el registro de impresión no indica si una página fue a color.
- **Panel instalable como PWA** (PR #20): manifest, iconos y service worker («red primero», nunca cachea `/api/*`). El service worker solo funciona con https o localhost.
- **Tendencia mensual y comparación entre impresoras** en Estadísticas (PR #21), con endpoint `GET /api/trends?months=1..24`.
- **Avisos de consumibles bajos** por Telegram, webhook JSON y correo (PR #22). Se envía una vez por consumible y se reenvía si el nivel vuelve a bajar.
- **Perfiles HP, Brother y Canon** (PR #23). Son perfiles nuevos, todavía sin verificar en hardware real.
- **Recibos PDF por cliente** (PR #24): clientes con impresoras asignadas, datos del negocio, recibo en `GET /api/clients/{id}/receipt.pdf`, comando `copy-count receipt` y botón en Reportes.

### Cambiado
- La documentación de la versión en el README pasa a 0.4.0.

### Sin verificar en hardware real
- Telegram y webhook reales (PR #22). La Epson L3250 no informa tinta por SNMP, así que no generará avisos de consumibles.
- Perfiles HP, Brother y Canon (PR #23): los OID vienen de fuentes públicas que no coinciden del todo.
- Recibos PDF con datos reales (PR #24): la fuente Helvetica (Latin-1) muestra «?» para algunos símbolos de moneda.
- Panel como PWA en un celular real, con instalación en Android e iOS (PR #20).
- Cuotas con registros reales de impresión (PR #19).
- Tendencia mensual con datos de varios meses (PR #21).

## [0.3.0]

### Cambiado
- Rediseño del panel (PR #17): barra superior fija con 7 secciones, tema con tonos de tóner, modo claro y oscuro, y diseño para móvil.

## [0.2.0]

### Añadido
- Descubrimiento de impresoras en la red, estadísticas, costos, alertas, envío de Excel por correo y programado, nivel de tinta, reportes por usuario, icono en la bandeja (Windows y Linux), autenticación, perfiles comunitarios, respaldo y restauración, e interfaz en español, inglés, portugués y francés (PRs #5 a #16).

### Sin verificar en hardware real
- Descubrimiento, SMTP, bandeja, exportación en Windows y traducciones a portugués y francés.

## [0.1.0]

- Primera versión publicada: contador de copias por impresora (color y B/N) con panel en el navegador, exportación a Excel e instaladores.

[0.4.0]: https://github.com/slevenlio27/copy-count/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/slevenlio27/copy-count/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/slevenlio27/copy-count/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/slevenlio27/copy-count/releases/tag/v0.1.0
