# Cómo conectar tu impresora

## 1. Activa SNMP
La mayoría de impresoras de red traen SNMP v1/v2c activado con la comunidad `public`. Si no responde, actívalo en la página web de la impresora (sección Red / SNMP).

## 2. Perfiles de contadores
Al agregar una impresora por IP, deja el perfil en **Automático**: Copy Count lee `sysObjectID`, `sysDescr` y el modelo (Epson, `hrDeviceDescr`) por SNMP, reconoce la marca y elige el perfil integrado. Si no la reconoce, usa **Solo total**. También puedes elegir un perfil a mano.

Perfiles integrados (datos en `internal/profiles/profiles.json`):

| Perfil | Estado | Qué lee |
|---|---|---|
| Epson L-series / EcoTank | **verificado** (L3250) | total, color, B/N |
| Epson (otros modelos) | no verificado | total, color, B/N (mismos OID) |
| HP | no verificado | total, color, B/N (OID de un foro) |
| Kyocera | no verificado | total, color, B/N (candidatos) |
| Canon, Xerox, Lexmark, Ricoh, Brother, Samsung, Sharp, Konica Minolta / Develop, OKI, Toshiba TEC, Dell, Fujifilm / Fuji Xerox, Pantum | no verificado | solo total |
| Solo total (estándar) | estándar | `prtMarkerLifeCount` (`1.3.6.1.2.1.43.10.2.1.4.1.1`) |
| Personalizado | tú | los OID que indiques |

**Validación automática:** cuando un perfil lee color y B/N, Copy Count comprueba que color + B/N ≈ total (2 % de tolerancia). Si no cuadra, descarta color y B/N, guarda solo el total y muestra un aviso en el panel: el perfil no corresponde a ese modelo. Ojo: la comprobación no detecta OID de color y B/N intercambiados; en un perfil «no verificado», imprime una página a color y confirma que sube el contador de color.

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
