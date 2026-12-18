# Guía de usuario

Esta guía explica cómo instalar Copy Count, agregar tus impresoras, leer sus contadores y sacar el resumen y el Excel.

## Índice

1. [Instalación](#1-instalación)
2. [Primer arranque](#2-primer-arranque)
3. [Agregar una impresora](#3-agregar-una-impresora)
4. [Perfiles SNMP y OID personalizados](#4-perfiles-snmp-y-oid-personalizados)
5. [Captura manual](#5-captura-manual)
6. [Resumen diario](#6-resumen-diario)
7. [Exportar a Excel](#7-exportar-a-excel)
8. [Modo de prueba (sin impresora)](#8-modo-de-prueba-sin-impresora)
9. [Opciones de la línea de comandos](#9-opciones-de-la-línea-de-comandos)
10. [Dónde están mis datos](#10-dónde-están-mis-datos)
11. [Problemas frecuentes](#11-problemas-frecuentes)

## 1. Instalación

Copy Count es un solo archivo ejecutable. No necesitas instalar base de datos ni servidor.

1. Ve a la página de [Releases](https://github.com/slevenlio27/copy-count/releases) del proyecto.
2. Descarga el archivo de tu sistema operativo (Windows, macOS o Linux, según tu equipo).
3. Guárdalo en una carpeta que recuerdes, por ejemplo `Documentos\copy-count`.

Si no encuentras un instalador para tu sistema, puedes compilar el programa desde el código fuente: ver [Compilar](../README.md#compilar).

## 2. Primer arranque

Abre una terminal en la carpeta del programa y ejecuta:

```
copy-count
```

Verás un mensaje parecido a este:

```
Copy Count … — panel en http://127.0.0.1:8080  (base de datos: …)
```

Abre `http://127.0.0.1:8080` en tu navegador. Esa es la pantalla principal (el panel). Mientras la terminal esté abierta, el programa sigue funcionando. Para detenerlo, presiona `Ctrl+C`.

> La primera vez que abras el panel te pedirá **crear el administrador** (usuario y contraseña). Si solo lo usas en tu propio equipo puedes elegir *Continuar sin contraseña*. Si quieres verlo desde otro equipo de tu red, consulta la [opción `-addr`](#9-opciones-de-la-línea-de-comandos) y la sección [Acceso con contraseña](#acceso-con-contraseña).

## 3. Agregar una impresora

En el bloque **Agregar impresora** del panel:

| Campo | Qué poner |
|---|---|
| Nombre | Un nombre para reconocerla, por ejemplo "Recepción color". |
| Modo | **Automático (SNMP)** si la impresora está en la red y responde a SNMP. **Captura manual** si no puedes o no quieres usar SNMP. |
| Dirección | Solo en modo SNMP. La IP de la impresora, por ejemplo `192.168.1.50`. Si usa otro puerto, escríbelo así: `192.168.1.50:161`. |
| Comunidad | Solo en modo SNMP. Normalmente `public`. Debe coincidir con la configurada en la impresora. |
| Perfil | Ver [perfiles SNMP](#4-perfiles-snmp-y-oid-personalizados). |

Pulsa **Agregar**. La impresora aparece en la lista **Impresoras**.

Para una impresora en modo SNMP, pulsa **Leer ahora** para tomar una lectura en ese momento. Si la lectura falla, la lista muestra el motivo.

Para quitar una impresora, pulsa **Quitar**. Se borra también su historial.

### Buscar impresoras en la red

En vez de escribir la IP, pulsa **Buscar impresoras** (bloque **Buscar impresoras en la red**). Copy Count recorre las subredes de tu equipo preguntando por SNMP y, además, escucha los anuncios de impresoras (mDNS/Bonjour). La lista muestra dirección, modelo, marca detectada y si se puede leer sola; pulsa **Agregar** para registrarla con el perfil detectado.

- **Comunidad SNMP**: por defecto `public`. Cámbiala si tu red usa otra.
- **Rango (opcional)**: por ejemplo `192.168.1.0/24`. Vacío = las subredes de tu equipo.
- Límites de seguridad: solo redes privadas (192.168.x.x, 10.x.x.x, 172.16–31.x.x), máximo 1024 direcciones, una búsqueda a la vez y una pausa de 10 segundos entre búsquedas.
- Las impresoras que solo aparecen por mDNS (sin SNMP) se agregan en modo **captura manual**.
- Si no aparece tu impresora: verifica que esté encendida, en la misma red (no en una red de invitados) y con SNMP activo.

## 4. Perfiles SNMP y OID personalizados

Un **OID** es la dirección de un contador dentro de la impresora. Copy Count necesita saber qué OID leer.

### Automático (recomendado)

Es la opción por defecto. Copy Count identifica la marca y el modelo por SNMP y elige el perfil integrado (Epson, HP, Canon, Xerox, Lexmark, Ricoh, Kyocera, Brother, Samsung, Sharp, Konica Minolta, OKI, Toshiba, Dell, Fujifilm, Pantum). Si no reconoce la marca, usa el perfil estándar. Solo el perfil de Epson L-series está verificado; los demás aparecen como **no verificado** (ver [compatibilidad](compatibilidad.md)). Si el color y el B/N leídos no suman el total, Copy Count los descarta, guarda solo el total y muestra un aviso.

### Perfil estándar ("generic")

Lee el total de páginas de por vida (`prtMarkerLifeCount`, Printer-MIB). Casi todas las impresoras de red lo soportan. Da el **total** de copias, sin separar color y blanco y negro.

Úsalo si solo te interesa el total o si todavía no sabes los OID de color de tu modelo.

### Perfil personalizado ("custom")

Indicas tú los OID:

- **OID total**: contador de páginas totales.
- **OID color**: contador de páginas a color.
- **OID B/N**: contador de páginas en blanco y negro.

Cada campo es opcional. Si indicas OID total, ese valor se usa para el total. Si no indicas OID total pero sí color y B/N, el total del resumen es la suma de los dos.

### Cómo encontrar los OID de tu impresora

1. Busca en la documentación o en la página web de la impresora (sección de contadores o SNMP) los OID de color y blanco y negro.
2. Si no aparecen, puedes recorrer el árbol SNMP de la impresora con `snmpwalk`, desde un equipo con esa herramienta instalada:

   ```
   snmpwalk -v2c -c public 192.168.1.50 1.3.6.1.4.1
   ```

   Busca valores que cambien al imprimir: son los contadores.
3. Confirma el resultado imprimiendo una página de cada tipo y leyendo de nuevo. El contador debe subir en la misma cantidad de hojas.

Si lo lograste con tu modelo, agrégalo a la [lista de compatibilidad](compatibilidad.md). Así ayudas a otros usuarios. Para generar el perfil de tu modelo desde un `snmpwalk` (en el panel, «Compartir el perfil de mi impresora», o con `copy-count profile`), mira [perfiles de la comunidad](perfiles-comunitarios.md).

## 5. Captura manual

Úsala si la impresora no tiene SNMP o si no está en la red.

1. Crea la impresora con **Modo: Captura manual**.
2. Lee los contadores en el menú de la impresora (Total, Color y B/N).
3. En la tarjeta de la impresora, escribe los valores y pulsa **Guardar lectura**. La fecha y hora se registran al guardar.

Hazlo con la frecuencia que necesites, por ejemplo una vez al día al cerrar.

La primera lectura de una impresora marca el punto de partida (cuenta 0). Las copias se cuentan a partir de la segunda lectura.

## 6. Resumen diario

La sección **Resumen del día** muestra, para cada impresora:

- Total de copias del día
- Copias a color
- Copias en blanco y negro

Cambia la fecha con el selector **Fecha** o pulsa **Hoy** para volver al día actual. Un día cuenta las copias que aumentaron entre la última lectura del día anterior y la última lectura de ese día.

Ejemplo: si a las 8:00 el contador marcaba 1.000 y a las 18:00 marca 1.050, el día tiene 50 copias.

Si la impresora se reinicia o cambian su placa de control y el contador baja, Copy Count toma la nueva lectura como punto de partida y no resta nada.

### Estadísticas y gráficos

El bloque **Estadísticas** muestra, para los últimos 7, 30, 90 días o el último año:

- Tarjetas con el total de copias y el reparto entre color y blanco y negro.
- Un gráfico de barras con las copias por **día, semana o mes** (elige en *Agrupar por*; las semanas empiezan en lunes).
- Una comparación entre impresoras.

Pasa el cursor sobre una barra para ver el valor exacto. Si una impresora solo informa el total, esa parte se dibuja en gris como **Sin desglose**. Los gráficos se dibujan dentro del propio programa: funcionan sin internet.

### Costos

En el bloque **Costos** escribe la moneda y el precio de una copia a color y de una en blanco y negro, y pulsa **Guardar precios**. Ese es el precio global.

- Cada impresora puede tener su propio precio: escríbelo en la tabla (vacío = usa el global) y pulsa **Guardar** en su fila.
- La tabla muestra, para el mes elegido, las copias y el costo de cada impresora, más el total.
- El costo también aparece en el resumen del día y en las tarjetas de Estadísticas.
- Las páginas «sin desglose» (impresoras que solo informan el total) se cobran al precio de blanco y negro.
- El precio se aplica al historial completo con el valor vigente: si lo cambias, se recalculan también los meses anteriores.

### Alertas

El bloque **Alertas** permite definir **límites de copias**: elige la impresora (o *Cada impresora*), la medida (total o solo color), el periodo (por día o por mes) y el límite.

- Al llegar al **80 %** del límite aparece un aviso naranja; al alcanzarlo o superarlo, uno rojo.
- Los avisos activos se muestran arriba del panel y se recalculan cada vez que se actualiza.
- Una impresora SNMP que lleva **más de 3 horas** sin poder leerse (o que nunca se pudo leer) genera un aviso rojo de que **no responde**. Los avisos sobre perfiles no cuentan como impresora caída.
- Quitar una impresora borra también sus límites.

### Correo diario y exportes programados

El bloque **Correo y exportes programados** hace dos cosas a la hora que indiques (por defecto 20:00, hora de tu equipo):

1. **Resumen diario por correo**: marca *Enviar resumen diario por correo* y rellena el servidor SMTP, el puerto, la seguridad, el usuario y la contraseña, el remitente y los destinatarios (varios, separados por coma). El mensaje trae las copias del día por impresora (total, color y B/N), el costo si configuraste precios, y los avisos activos. *Adjuntar Excel del mes* añade el Excel del mes en curso. Pulsa **Enviar resumen ahora** para probar.
2. **Exporte automático a Excel**: elige cada día, cada semana (el domingo, de lunes a domingo) o cada mes (el último día) y una carpeta. Copy Count guarda ahí un archivo `copy-count_<desde>_<hasta>.xlsx`.

Valores típicos para el SMTP:

| Servicio | Servidor | Puerto | Seguridad |
|---|---|---|---|
| Gmail (con contraseña de aplicación) | `smtp.gmail.com` | 587 | STARTTLS |
| Outlook / Microsoft 365 | `smtp.office365.com` | 587 | STARTTLS |
| Servidor propio con SSL | el tuyo | 465 | SSL/TLS |

Importante: el programa debe estar abierto. Si estaba cerrado a la hora indicada, la tarea corre al abrirlo ese mismo día (una vez por día). Si un envío falla no se reintenta ese día; el motivo aparece en *Última tarea*. La contraseña SMTP se guarda **sin cifrar** en la base de datos de tu equipo: usa una contraseña de aplicación, no la principal. La contraseña nunca se muestra de nuevo en el panel; dejar el campo vacío la conserva.

### Nivel de tinta y tóner

En cada impresora SNMP, la lista **Impresoras** muestra una barra por consumible (negro, cian, magenta, amarillo, caja de residuos…) con su porcentaje. Los niveles se leen junto con los contadores (cada 60 minutos o con **Leer ahora**), por el estándar Printer-MIB.

- **Aviso naranja** cuando queda el 15 % o menos; **rojo** con el 5 % o menos. Una caja de residuos avisa al 90 % lleno y marca rojo al 98 %. Los avisos salen arriba del panel y en el correo diario.
- *Queda, cantidad desconocida*: la impresora solo dice que no está vacío.
- *No informa el nivel por SNMP*: muchas impresoras de tanque de tinta no miden la cantidad. Por ejemplo, el volcado SNMP de una **Epson L3250** muestra las cuatro botellas (Black, Cyan, Magenta, Yellow) con nivel y capacidad «desconocido» (-2), tanto en el estándar como en la MIB propia de Epson; en ese caso Copy Count no puede mostrar porcentajes ni avisar.
- Con la impresora simulada (`copy-count mock`) ves ejemplos de todos los casos.

### Reportes por usuario y departamento

Los contadores SNMP no dicen **quién** imprimió. Para eso Copy Count importa el registro de impresión del sistema y agrupa las páginas por usuario, por departamento o por impresora. En el bloque **Reportes por usuario y departamento** elige el rango de fechas, la agrupación y, si quieres, **Exportar a Excel**.

Limitaciones importantes: estos registros **no indican si la página fue a color**, así que el reporte da páginas y trabajos, y el costo mostrado es una **estimación al precio de blanco y negro**. Solo cuentan lo impreso a través del servidor de impresión donde se generó el registro.

**Importar un registro** (desplegable *Importar registro de impresión*): elige el formato y el archivo. Reimportar el mismo archivo no duplica trabajos, así que puedes importar el registro completo cada vez.

- **Linux / macOS (CUPS)**: el archivo es `/var/log/cups/page_log` (puede requerir permisos de lectura o copiarlo). Formato *CUPS*. Si CUPS escribe una línea «total» por trabajo se usa esa; si no, se suman las páginas × copias.
- **Windows**: el registro de eventos *Microsoft-Windows-PrintService/Operational* (evento 307) debe estar habilitado (Visor de eventos → Aplicaciones y servicios → Microsoft → Windows → PrintService → Operativo → Habilitar registro). Después, en PowerShell, exporta un CSV:

  ```
  Get-WinEvent -FilterHashtable @{LogName='Microsoft-Windows-PrintService/Operational';Id=307} | ForEach-Object { $d=([xml]$_.ToXml()).Event.UserData.DocPrinted; [pscustomobject]@{Time=$_.TimeCreated.ToString('s');User=$d.Param3;Printer=$d.Param5;Pages=$d.Param8;Document=$d.Param2} } | Export-Csv -NoTypeInformation -Encoding UTF8 trabajos.csv
  ```

  e impórtalo con el formato *CSV*. (Esta exportación no se probó en un Windows real; si los nombres de los parámetros del evento cambian en tu versión, ajusta `Param3`, `Param5`, `Param8` o arma el CSV por otro medio.)
- **CSV genérico**: cualquier CSV con columnas `Time`/`Fecha`, `User`/`Usuario`, `Printer`/`Impresora`, `Pages`/`Páginas` y, opcionalmente, `Document` y `JobId`. Acepta coma o punto y coma.
- **Desde la terminal** (útil para automatizar con `cron`): `copy-count import -format cups -file /var/log/cups/page_log`.

**Departamentos**: en el desplegable *Departamentos de los usuarios* escribe el departamento de cada usuario (se guarda al salir del campo). Los usuarios sin departamento se agrupan como «(sin departamento)».

## 7. Exportar a Excel

1. Pulsa **Exportar a Excel** en el panel.
2. Elige el rango de fechas.
3. Se descarga un archivo `.xlsx`.

El archivo tiene una hoja llamada **Resumen diario** con las columnas: Fecha, Impresora, Total, Color, Blanco y negro y Costo. Al final aparece la fila de totales. Una segunda hoja, **Costo por mes**, tiene una fila por impresora y mes con sus copias y su costo.

## 8. Modo de prueba (sin impresora)

Si quieres probar el programa antes de conectar una impresora real, Copy Count incluye una impresora simulada:

1. En una terminal, ejecuta:

   ```
   copy-count mock
   ```

   Déjala abierta. Simula una impresora en `127.0.0.1:1161` cuyos contadores suben con el tiempo.
2. En otra terminal, ejecuta `copy-count` y abre el panel.
3. Agrega una impresora con estos datos:
   - Modo: **Automático (SNMP)**
   - Dirección: `127.0.0.1:1161`
   - Comunidad: `public`
   - Perfil: **personalizado**
   - OID total: `1.3.6.1.2.1.43.10.2.1.4.1.1`
   - OID color: `1.3.6.1.4.1.99999.1.1`
   - OID B/N: `1.3.6.1.4.1.99999.1.2`
4. Pulsa **Leer ahora** varias veces, o espera a que pase una lectura automática.

## 9. Opciones de la línea de comandos

```
copy-count [opciones]
```

| Opción | Por defecto | Descripción |
|---|---|---|
| `-addr` | `127.0.0.1:8080` | Dirección donde se sirve el panel. Usa `0.0.0.0:8080` para permitir acceso desde la red. |
| `-db` | Carpeta de datos del usuario | Ruta del archivo de base de datos SQLite. |
| `-interval` | `60m` | Cada cuánto se leen las impresoras SNMP, por ejemplo `30m`. |
| `-version` | | Muestra la versión y termina. |

Comandos:

| Comando | Descripción |
|---|---|
| `copy-count backup`, `verify`, `restore` | Copias de seguridad (ver [Dónde están mis datos](#10-dónde-están-mis-datos)). |
| `copy-count profile` | Genera o valida perfiles de impresora ([guía](perfiles-comunitarios.md)). |
| `copy-count mock` | Impresora SNMP simulada para pruebas (ver [modo de prueba](#8-modo-de-prueba-sin-impresora)). Acepta `-addr`, por defecto `127.0.0.1:1161`. |

### Idioma del panel

El panel está en español, inglés (English), portugués (Português) y francés (Français). Al abrirlo elige el idioma de tu navegador (si no está disponible, español); el selector de la esquina superior cambia el idioma y el navegador lo recuerda. Sin salir de la página, los textos, números y fechas cambian al instante.

Límites actuales: el correo de resumen diario, los archivos de Excel y el texto que escribe el propio programa en los registros siguen en español; los avisos de impresoras con nombres de consumibles dependen de lo que informe cada impresora. Para añadir o corregir una traducción mira [CONTRIBUTING](../CONTRIBUTING.md#traducciones).

### Acceso con contraseña

- **Primer arranque**: el panel pide crear el administrador (usuario de 3 a 40 caracteres con letras, números, `.`, `-` o `_`; contraseña de 8 a 128 caracteres). Mientras no exista, no se puede ver ningún dato.
- **Uso local cómodo**: cuando el panel escucha solo en este equipo (`127.0.0.1`, lo normal), la pantalla inicial ofrece **Continuar sin contraseña**. Más tarde puedes pulsar **Activar contraseña** (arriba a la derecha) para crear el administrador. Si cambias `-addr` para abrirlo a la red, esa opción se ignora y se exige crear el administrador.
- **Iniciar sesión**: la sesión dura 12 horas, o 30 días si marcas *Mantener la sesión 30 días*. **Salir** la cierra.
- **Usuarios** (solo administradores, bloque *Usuarios del panel*): agrega usuarios con rol **Administrador** (todo) o **Solo consulta** (ver y exportar, sin cambiar nada ni ver usuarios ni la configuración de correo), restablece contraseñas y quita usuarios. Siempre debe quedar un administrador y no puedes borrar tu propia cuenta. Cada quien puede cambiar su contraseña; al hacerlo se cierran sus otras sesiones.
- **Seguridad**: las contraseñas se guardan con Argon2id (nunca en claro); la sesión usa una cookie `HttpOnly` y `SameSite=Strict` y en la base solo se guarda su huella; tras 5 intentos fallidos el acceso se bloquea 5 minutos; en uso local se rechazan peticiones con otro nombre de equipo (defensa contra DNS rebinding) y las escrituras desde otros orígenes.
- **Límite importante**: Copy Count habla HTTP sin cifrar. Para abrirlo en una red usa solo redes de confianza o ponlo detrás de un proxy con HTTPS (la cookie se marca `Secure` si llega `X-Forwarded-Proto: https`). Si olvidas la contraseña de todos los administradores, detén el programa y borra las filas de la tabla `users` de la base de datos (o la base entera si no te importa el historial).

### Icono en la bandeja del sistema

Además de `copy-count`, los paquetes de **Windows y Linux** incluyen `copy-count-tray`: es el mismo programa (mismas opciones `-addr`, `-db` e `-interval`) con un icono junto al reloj. El menú del icono tiene **Abrir panel** (abre el navegador en la dirección del panel) y **Salir** (cierra Copy Count). Con `-open` abre el panel al arrancar. Úsalo en lugar de `copy-count`, no a la vez.

- En **Windows** funciona sin ventana de consola; puedes ponerlo en la carpeta Inicio para que arranque con la sesión.
- En **Linux** el icono necesita un entorno de escritorio con bandeja (StatusNotifier/AppIndicator; en GNOME hay que instalar la extensión *AppIndicator*). Si no hay bandeja, el programa sigue funcionando y el panel se abre a mano en el navegador.
- En **macOS** no hay versión con icono (exigiría compilar con CGO); usa `copy-count` y abre el panel en el navegador.
- Compilar desde el código: `make tray`.

### Recibos en PDF por cliente

En **Reportes → Recibos por cliente** puedes registrar clientes y asignarle a cada uno una o más impresoras. El botón **Recibo PDF** genera un recibo (A4) con las copias a color y en blanco y negro de esas impresoras en el periodo elegido, cobradas con los precios de **Ajustes** (los de cada impresora si los tiene). Las páginas que la impresora no desglosa por color se cobran como blanco y negro.

Los datos del negocio (nombre, ID fiscal, dirección, teléfono, correo, impuesto en %, prefijo y nota al pie) se editan en **Datos del negocio en el recibo**. El número del recibo es `PREFIJO-cliente-AAAAMM` (por ejemplo `R-0003-202611`): el mismo cliente y mes siempre dan el mismo número. El recibo puede salir en español, inglés, portugués o francés.

Desde la línea de comandos:

```
copy-count receipt -list                                  # clientes registrados
copy-count receipt -client "Acme S.A." -lang es           # mes pasado
copy-count receipt -client 3 -from 2026-11-01 -to 2026-11-15 -out acme.pdf
```

El PDF usa la fuente estándar Helvetica (Latin-1): símbolos de moneda poco comunes pueden salir como «?». Es un recibo de consumo, no una factura con validez fiscal.

## 10. Dónde están mis datos

Todos los datos (impresoras, lecturas y resúmenes) están en un único archivo SQLite:

- Windows: `%APPDATA%\copy-count\copy-count.db`
- macOS: `~/Library/Application Support/copy-count/copy-count.db`
- Linux: `~/.config/copy-count/copy-count.db`

Para usar otra ubicación, usa la opción `-db`.

### Copias de seguridad y restauración

- **Desde el panel** (administradores): bloque *Copias de seguridad* → **Descargar copia de seguridad**. Es un archivo `.db` consistente aunque el programa esté funcionando. Incluye las cuentas del panel (con hash), así que guárdalo en un lugar seguro.
- **Desde la terminal**: `copy-count backup [-out copia.db]` hace la copia y comprueba su integridad; `copy-count verify copia.db` revisa una copia (integridad de SQLite y que sea de Copy Count).
- **Restaurar desde el panel**: *Restaurar una copia* → elige el archivo. Se valida (si está dañado o no es de Copy Count se rechaza) y queda pendiente; al **reiniciar Copy Count** se aplica. La base anterior se conserva como `copy-count.db.antes-de-restaurar-AAAAMMDD-HHMMSS.bak`.
- **Restaurar desde la terminal** (con Copy Count cerrado): `copy-count restore -file copia.db`.
- **Copia automática al actualizar**: si abres una base creada por una versión anterior con una estructura distinta, Copy Count guarda antes una copia `copy-count.db.antes-de-actualizar-vN.bak` junto a la base. Si algo sale mal, restáurala con `copy-count restore`. Puedes borrar esas copias cuando todo funcione.

## 11. Problemas frecuentes

**No se abre el panel en el navegador.** Revisa que la terminal siga abierta con el programa en ejecución y que la dirección sea `http://127.0.0.1:8080`. Si el puerto está ocupado, usa `-addr 127.0.0.1:8081`.

**"sin respuesta" al leer una impresora SNMP.**
- Comprueba que la IP sea correcta y que el equipo esté encendido en la misma red.
- Activa SNMP v1/v2c en la impresora (sección Red o SNMP de su panel web).
- Revisa que la comunidad coincida. La más común es `public`.
- Prueba la lectura con `snmpwalk` desde otro equipo para descartar un firewall.

**"la impresora no devolvió ningún contador".** El OID no existe en esa impresora o no es compatible. Prueba el perfil estándar o revisa los OID en la documentación del modelo.

**El resumen muestra 0 copias en un día.** Un día necesita al menos dos lecturas para contar copias: una al final del día anterior (o al inicio) y otra al final del día. Si la impresora está en modo SNMP, revisa que las lecturas automáticas estén funcionando (la tarjeta de la impresora muestra "Último error"). Si es captura manual, registra una lectura al final del día.

**El total no coincide con color más B/N.** Si indicaste OID total, el resumen usa ese valor aunque color y B/N den otra suma. Esto es normal si la impresora cuenta de forma distinta. Si no indicaste OID total, el total es la suma de color y B/N.

Si tu problema no está aquí, abre un [issue](https://github.com/slevenlio27/copy-count/issues/new/choose).
