# Cómo conectar tu impresora

## 1. Activa SNMP
La mayoría de impresoras de red traen SNMP v1/v2c activado con la comunidad `public`. Si no responde, actívalo en la página web de la impresora (sección Red / SNMP).

## 2. Perfiles de contadores
- **Solo total (estándar):** lee `prtMarkerLifeCount` (`1.3.6.1.2.1.43.10.2.1.4.1.1`, Printer-MIB), disponible en casi todas las impresoras. Da el total de páginas, sin separar color y B/N.
- **Personalizado:** tú indicas los OID de total, color y/o blanco y negro. Los OID de color y B/N dependen del fabricante y del modelo; consúltalos en la documentación de tu impresora o con `snmpwalk -v2c -c public IP 1.3.6.1.4.1`. Cada campo es opcional: si solo informas color y B/N, el total es su suma.

> En esta versión no se incluyen OID de fabricantes porque no se han podido verificar con impresoras reales. Si descubres los de tu modelo, abre un *issue* o PR para agregarlos como perfil.

## 3. Sin SNMP: captura manual
Anota los contadores del menú de la impresora (Total / Color / B/N) y guárdalos en el panel. El resumen diario calcula la diferencia entre lecturas. La primera lectura de una impresora solo fija el punto de partida (cuenta 0).

## Probar sin impresora
```
copy-count mock            # impresora simulada en 127.0.0.1:1161 (UDP)
```
Agrégala en el panel con dirección `127.0.0.1:1161`, perfil personalizado, OID total `1.3.6.1.2.1.43.10.2.1.4.1.1`, color `1.3.6.1.4.1.99999.1.1`, B/N `1.3.6.1.4.1.99999.1.2`.

## Ver también

- [Compatibilidad de impresoras](compatibilidad.md): modelos probados y cómo verificar OID nuevos.
- [Guía de usuario](guia-usuario.md): instalación, perfiles, resumen y Excel.
