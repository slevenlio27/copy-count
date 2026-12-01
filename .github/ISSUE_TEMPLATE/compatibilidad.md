---
name: Compatibilidad de impresora
about: Reporta una impresora probada o sus OID de color y B/N
labels: printer-compatibility
---

## Impresora

- Fabricante:
- Modelo:
- Versión de firmware:
- Conexión (red, cable, otra):

## SNMP

- Versión: v2c / otra
- Comunidad: `public` u otra (escribe COMUNIDAD si no es pública)
- IP: IP_IMPRESORA (no la publiques completa si no quieres)

## OID encontrados

| Contador | OID | Nivel de verificación |
|---|---|---|
| Total | | |
| Color | | |
| B/N | | |

## Prueba realizada

<!-- Describe los pasos: lectura inicial, impresiones de color y B/N, segunda lectura y resultados. -->

- Lectura inicial:
- Impresión a color (número de hojas):
- Impresión en B/N (número de hojas):
- Lectura final:

## Comando utilizado

```
snmpwalk -v2c -c COMUNIDAD IP_IMPRESORA 1.3.6.1.4.1
```

## Notas

<!-- Otros datos útiles: si el OID cambia con el firmware, si solo funciona en cierto modo, etc. -->
