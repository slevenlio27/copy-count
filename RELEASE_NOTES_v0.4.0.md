# Copy Count v0.4.0

Esta versión añade control de cuotas, avisos de consumibles por mensajería, tendencias, recibos en PDF y una versión instalable del panel en el celular.

## Novedades

- **Cuotas de copias por usuario o departamento.** Define un límite y Copy Count avisa al 80 % y al 100 %. Las cuotas cuentan páginas totales; el color se controla por impresora.
- **Panel instalable (PWA).** Desde el navegador del celular puedes instalar el panel como una app. Funciona con https o localhost; en una red local por http solo hay acceso directo.
- **Tendencia mensual.** En Estadísticas verás la evolución de color y B/N mes a mes, y una comparación entre impresoras (hasta 24 meses).
- **Avisos de consumibles bajos** por Telegram, webhook JSON o correo. Cada aviso llega una vez, y vuelve a llegar si el consumible baja de nuevo tras reponerse.
- **Perfiles HP, Brother y Canon.** Se suman a los perfiles de Epson y a los perfiles comunitarios.
- **Recibos en PDF por cliente.** Asigna impresoras a un cliente, define los datos de tu negocio y descarga el recibo del mes desde Reportes o con `copy-count receipt`. Está en español, inglés, portugués y francés.

## Para actualizar

- Desde **Ajustes → Actualizaciones** puedes instalar la versión nueva con un clic. Tus datos no se tocan, y si se actualiza una base con otra estructura, se guarda una copia antes (`copy-count.db.antes-de-actualizar-vN.bak`).

## Pendiente de verificar en hardware real

Estas funciones están probadas con datos sintéticos o en pruebas aisladas, y todavía no con impresoras, cuentas o celulares reales:

- Avisos por Telegram y webhook reales (PR #22). La Epson L3250 no informa nivel de tinta por SNMP, así que no generará avisos de consumibles.
- Perfiles HP, Brother y Canon (PR #23). Los OID de Canon y Brother no coinciden del todo entre fuentes públicas. Si usas una de estas marcas, comparte un `snmpwalk` y una hoja de uso para confirmarlo.
- Recibos PDF (PR #24). No son factura fiscal. La fuente usada no muestra algunos símbolos de moneda (aparecen como «?»).
- Panel como PWA en Android e iOS (PR #20).
- Cuotas con registros reales de impresión (PR #19) y tendencias con varios meses de datos (PR #21).

Si encuentras un problema en alguna de estas funciones, abre un issue en el repositorio con tu modelo de impresora y tu sistema operativo.
