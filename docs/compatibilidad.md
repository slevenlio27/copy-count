# Compatibilidad de impresoras

Esta página lista los modelos que alguien ha probado con Copy Count y qué tan bien funcionan. Es una lista colaborativa: si tienes una impresora, **tu prueba es valiosa aunque sea solo para el perfil estándar**.

> Copy Count detecta la marca automáticamente y trae perfiles integrados para HP, Canon, Xerox, Lexmark, Ricoh, Kyocera, Brother y Epson. Solo el de **Epson L-series/EcoTank** está verificado (L3250); los demás figuran como **no verificado** hasta que alguien los pruebe con una impresora real. Los OID de color y blanco y negro dependen del modelo, así que cada entrada de la tabla de abajo debe venir de una prueba real.

## Perfiles integrados

| Perfil | Estado | OID color | OID B/N | Notas |
|---|---|---|---|---|
| Epson L-series / EcoTank | verificado | `1.3.6.1.4.1.1248.1.2.2.27.1.1.3.1.1` | `1.3.6.1.4.1.1248.1.2.2.27.1.1.4.1.1` | Probado en L3250. |
| Epson (otros modelos) | no verificado | los mismos | los mismos | Sin probar fuera de la L-series. |
| HP (LaserJet / PageWide / OfficeJet) | no verificado | `1.3.6.1.4.1.11.2.3.9.4.2.1.4.1.2.7.0` | `1.3.6.1.4.1.11.2.3.9.4.2.1.4.1.2.6.0` | HP-LASERJET-COMMON-MIB (total-color-page-count / total-mono-page-count). Escalares, llevan `.0`. Las HP de tinta de gama baja suelen no exponerlos: queda solo el total. |
| Kyocera | no verificado | `1.3.6.1.4.1.1347.42.2.1.1.1.7.1.1` | `1.3.6.1.4.1.1347.42.2.1.1.1.6.1.1` | Candidatos; en multifuncionales no cuentan copias. |
| Canon (imageRUNNER / i-SENSYS / LBP) | no verificado | `1.3.6.1.4.1.1602.1.11.1.3.1.4.106` | `1.3.6.1.4.1.1602.1.11.1.3.1.4.109` | CANON-MIB, modelos recientes. Equipos antiguos (C2020) usan 101 total y 108 B/N sin color separado: ahí se usa solo el total. |
| Brother (láser y multifuncionales) | no verificado | bloque `1.3.6.1.4.1.2435.2.3.9.4.2.1.5.5.10.0`, registro 2 | mismo bloque, registro 1 | Brother no publica OID numéricos: color y B/N van dentro de un bloque binario (`brInfoCounter`) que Copy Count decodifica (`blob` en el perfil). En monocromo no hay registro de color. |
| Xerox, Lexmark, Ricoh (también Savin, Lanier, Gestetner), Samsung, Sharp, Konica Minolta / Develop / Olivetti, OKI, Toshiba TEC, Dell, Fujifilm / Fuji Xerox, Pantum | no verificado | — | — | Solo total (estándar). Pantum se reconoce solo por el texto de sysDescr. |

Si una prueba tuya confirma (o corrige) un perfil, edita `internal/profiles/profiles.json` y actualiza esta tabla: ver [CONTRIBUTING](../CONTRIBUTING.md).

## Niveles de verificación

| Nivel | Significado |
|---|---|
| **Probada: total** | Se leyó el total con el perfil estándar (`prtMarkerLifeCount`) y el contador sube al imprimir. |
| **Probada: color y B/N** | Se encontraron OID de color y B/N, y el contador sube correctamente al imprimir en cada modo. |
| **Reportada** | Alguien lo usa, pero no hay una prueba documentada con los pasos de abajo. |

## Tabla

| Fabricante | Modelo | Versión de firmware | SNMP | Nivel | OID total | OID color | OID B/N | Quién lo probó | Notas |
|---|---|---|---|---|---|---|---|---|---|
| Epson | L3250 (L-series / EcoTank) | — | v2c | Probada: color y B/N (lectura verificada; falta confirmar subida con impresiones nuevas) | `1.3.6.1.2.1.43.10.2.1.4.1.1` | `1.3.6.1.4.1.1248.1.2.2.27.1.1.3.1.1` | `1.3.6.1.4.1.1248.1.2.2.27.1.1.4.1.1` | @slevenlio27 | Perfil integrado **Epson L-series / EcoTank**. Lecturas: total 907 = 370 color + 537 B/N; el B/N coincide con la hoja de uso. Otros modelos L-series probablemente usan los mismos OID: confírmalo. |
| _Ejemplo_ | _Modelo X_ | _1.2.3_ | v2c | Probada: total | `1.3.6.1.2.1.43.10.2.1.4.1.1` | — | — | _@tu-usuario_ | Ejemplo, bórralo al añadir la primera entrada real. |

_Si tu modelo funciona, agrega una fila con un pull request o abre un issue con la plantilla "Compatibilidad de impresora"._

## Cómo verificar una impresora

1. **Activa SNMP v2c** en la impresora y anota la comunidad (normalmente `public`).
2. **Lee el total.** Con `snmpget`, consulta el OID estándar:

   ```
   snmpget -v2c -c public IP_IMPRESORA 1.3.6.1.2.1.43.10.2.1.4.1.1
   ```

   Si responde con un número, el perfil estándar funciona.
3. **Busca los contadores de color y B/N.** Recorre el árbol del fabricante y busca valores que cambien:

   ```
   snmpwalk -v2c -c public IP_IMPRESORA 1.3.6.1.4.1
   ```

   Anota el OID y lee el valor. Un buen candidato es un número de contador que se parezca a un total de páginas.
4. **Confirma con impresiones reales.** Lee el contador, imprime una página a color y otra en blanco y negro, y vuelve a leer. Cada contador debe subir según lo impreso. Si una página a color sube el contador B/N, el OID no es el correcto.
5. **Repite la prueba** con una impresión de varias hojas para descartar que el número sea fijo o aleatorio.

## Cómo añadir tu modelo

1. Abre un issue con la plantilla **Compatibilidad de impresora**.
2. Incluye fabricante, modelo, firmware, los OID y el resultado de cada prueba.
3. Si quieres añadir una fila a la tabla, envía un pull request con ese cambio. Indica el nivel de verificación según tus pruebas.

No incluyas datos privados en la prueba: la IP de la impresora, nombres de red o la comunidad SNMP si no es `public`. Reemplázalos por `IP_IMPRESORA` y `COMUNIDAD`.

## Cuándo no agregar una impresora

- Si no pudiste imprimir en color o B/N para comprobarlo, márcala como **Reportada** o no la agregues.
- Si el OID responde con valores que no cambian al imprimir, no lo registres como verificado.
- Si el modelo no tiene SNMP, indícalo: la captura manual sigue siendo una opción válida.

## Epson: "sin respuesta" aunque `snmpget` funcione

Algunas Epson tardan varios segundos en contestar o ignoran las peticiones con varios OID. Copy Count pide cada OID por separado, espera 5 s por intento (2 reintentos) y prueba SNMP v1 si v2c no responde. Si aun así falla, comprueba que SNMP esté activo en la impresora y que la IP sea la correcta.

## Nivel de tinta y tóner

Se lee `prtMarkerSuppliesLevel` / `prtMarkerSuppliesMaxCapacity` (Printer-MIB, `1.3.6.1.2.1.43.11.1.1.9` y `.8`). Si ambos valen -2 la impresora no informa la cantidad.

| Marca | Modelo | Resultado | Notas |
|---|---|---|---|
| Epson | L3250 (EcoTank) | **No informa nivel** | Verificado con un volcado SNMP completo: las 4 botellas aparecen con nivel y capacidad -2 en `1.3.6.1.2.1.43.11.1.1.8/9` y también en la tabla propia de Epson (`1.3.6.1.4.1.1248.1.2.2.28.1.1.2/3`). No hay tabla de alertas (`prtAlert`). |
| Otras | — | Sin verificar | Los perfiles láser suelen informar porcentaje; confírmalo y agrégalo aquí. |

## HP, Brother y Canon: fuentes y estado

Estos tres perfiles se construyeron con **documentación pública, sin probar en hardware real**. Fuentes consultadas (fechas de consulta: diciembre de 2026):

- HP: HP-LASERJET-COMMON-MIB (`.5.0` total del motor, `.6.0` B/N, `.7.0` color) según [oidref.com](http://oidref.com/1.3.6.1.4.1.11.2.3.9.4.2.1.4.1.2.7) y la [referencia de OID de PrinterMS](https://www.printerms.com/en/resources/printer-oid-reference).
- Canon: script público de [contadores Canon](https://gist.github.com/pemitic/e765c540c45eee46085950cad07ca50b) (101/102 total, 106 color, 108/109 B/N) y la referencia de PrinterMS (tabla `1.3.6.1.4.1.1602.1.11.1.4.1.4`, tipos 101, 108, 122/123). **Las fuentes no coinciden del todo** en el significado de 108 y en la tabla: por eso el perfil es conservador y, si color + B/N no cuadra con el total, se descarta y se muestra un aviso.
- Brother: [BRN-Printer-sCounters-Info](https://github.com/saper-2/BRN-Printer-sCounters-Info) (MFC-L8650CDW: 3626 B/N + 5072 color = 8698) y [printer-care](https://github.com/joanmarcriera/printer-care).

Si tienes una de estas marcas, tu prueba es la más valiosa: sigue [perfiles comunitarios](perfiles-comunitarios.md) y marca el perfil como verificado.
