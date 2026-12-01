# Compatibilidad de impresoras

Esta página lista los modelos que alguien ha probado con Copy Count y qué tan bien funcionan. Es una lista colaborativa: si tienes una impresora, **tu prueba es valiosa aunque sea solo para el perfil estándar**.

> Copy Count incluye un perfil verificado para Epson L-series/EcoTank (probado en una L3250). Los OID de color y blanco y negro dependen del modelo, así que cada entrada de esta lista debe venir de una prueba real.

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
