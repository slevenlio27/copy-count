# Perfiles de impresora de la comunidad

Cada marca y modelo expone sus contadores de color y blanco y negro en OID distintos. Copy Count trae perfiles integrados (`internal/profiles/profiles.json`) y solo marca como **verificados** los que alguien probó con una impresora real. Esta página explica cómo generar y compartir uno.

## 1. Haz el volcado SNMP

Con `snmpwalk` (paquete `snmp` en Linux, `net-snmp` en macOS):

```
snmpwalk -v2c -c public -On IP_IMPRESORA 1.3.6.1.2.1.43  > volcado.txt
snmpwalk -v2c -c public -On IP_IMPRESORA 1.3.6.1.2.1.1  >> volcado.txt
snmpwalk -v2c -c public -On IP_IMPRESORA 1.3.6.1.4.1    >> volcado.txt
```

Justo antes, imprime la **hoja de uso/estado** de la impresora (menú de la impresora) y apunta los contadores de color, blanco y negro y total.

## 2. Genera el perfil

Desde la terminal:

```
copy-count profile -walk volcado.txt -color 370 -mono 537
```

o desde el panel, en «Compartir el perfil de mi impresora» (pega el volcado o súbelo e indica los dos contadores).

Sin los valores de la hoja de uso, el programa no puede saber qué OID es color y cuál B/N, y lo avisa. Con ellos, el perfil solo se marca `verified` si color + B/N coincide con el total (con una pequeña tolerancia).

## 3. Compártelo

Abre un issue con la plantilla **Perfil de impresora** y pega el JSON. También puedes enviar un PR: añade el objeto a `profiles.json`, el volcado (anonimizado) en `internal/profiles/testdata/` y un caso en `gen_test.go`.

El campo opcional `contributor` guarda tu usuario de GitHub para dar crédito.

## Validación automática

`copy-count profile -check internal/profiles/profiles.json` valida el archivo y se ejecuta en cada PR (CI). Las reglas: `id` en minúsculas con guiones; OID numéricos válidos; `oidColor` y `oidMono` juntos y distintos entre sí y del total; expresiones regulares que compilan; y un perfil `verified` debe explicar en `notes` cómo se verificó.

## Contadores dentro de un bloque binario (Brother)

Algunas marcas no exponen color y B/N como OID separados. Brother los guarda en un único OID de tipo OctetString con registros `id 01 04 valor` (valor de 32 bits, big-endian; `FF` termina). En el perfil se describe así, en vez de `oidColor`/`oidMono`:

```json
"blob": { "oid": "1.3.6.1.4.1.2435.2.3.9.4.2.1.5.5.10.0", "format": "brother-tlv", "color": 2, "mono": 1 }
```

`color` y `mono` son los ids de los registros. No se pueden mezclar con `oidColor`/`oidMono`. Para comprobar tu modelo: `snmpget -v2c -c public -On IP 1.3.6.1.4.1.2435.2.3.9.4.2.1.5.5.10.0` y comprueba que B/N + color = total.

## Privacidad

Antes de compartir un volcado, quita números de serie, direcciones MAC, nombres de usuario y nombres de equipos (busca `serial`, `MAC`, `@`).

## Datos reales ya incluidos

Solo el perfil de **Epson L3250** (EcoTank L-series) está verificado con datos reales; los demás están sin verificar y esperan tu prueba. Ver [compatibilidad](compatibilidad.md).
