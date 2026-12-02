---
name: Perfil de impresora
about: Comparte un perfil generado con Copy Count para que se añada a los perfiles verificados
labels: printer-profile
---

<!-- Guía: docs/perfiles-comunitarios.md. Genera el perfil con `copy-count profile -walk volcado.txt -color N -mono N`
     o desde el panel (Compartir el perfil de mi impresora). -->

## Impresora

- Fabricante y modelo:
- Versión de firmware (si la sabes):

## Hoja de uso

Contadores que muestra la propia impresora (hoja de estado/uso), con la fecha:

- Total:
- Color:
- Blanco y negro:

## Perfil generado

```json
PEGA AQUÍ EL JSON
```

## Verificación

- [ ] Los valores de la hoja de uso coinciden con el volcado (mismo momento).
- [ ] Imprimí una página en B/N y una a color y los contadores subieron donde esperaba.
- [ ] Revisé el volcado: no contiene números de serie, MAC ni nombres de usuario que no quiera compartir.

## Volcado (opcional)

<!-- Adjunta el archivo del snmpwalk (recortado o anonimizado) como fixture de pruebas. -->
