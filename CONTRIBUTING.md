# Contribuir a Copy Count

¡Gracias por tu interés! Copy Count es un proyecto pequeño. Cualquier ayuda cuenta: reportar errores, probar tu impresora, mejorar la documentación o escribir código.

> Copy Count is a small open source project. Bug reports, printer tests, documentation and code are all welcome. Issues and pull requests can be written in Spanish or English.

## Formas de ayudar

- **Probar tu impresora** (sobre todo **HP, Brother y Canon**, cuyos perfiles aún no están verificados en hardware real; ver [perfiles comunitarios](docs/perfiles-comunitarios.md)) y añadir sus OID a la [lista de compatibilidad](docs/compatibilidad.md). Es la contribución más útil ahora mismo.
- **Reportar un error** con la plantilla de [issue](https://github.com/slevenlio27/copy-count/issues/new/choose).
- **Proponer una mejora** con la plantilla de funcionalidad.
- **Mejorar la documentación**: corregir textos, aclarar pasos o traducir.
- **Escribir código**: revisa los issues etiquetados como `good first issue` (si existen) o pregunta antes de empezar algo grande.

## Antes de empezar

- Para cambios grandes, abre un issue primero para hablar del enfoque.
- Mantén el alcance pequeño: un pull request, un tema.
- Respeta el estilo del código que ya existe.

## Preparar el entorno

Requiere Go 1.24 o superior.

```
git clone https://github.com/slevenlio27/copy-count.git
cd copy-count
make test     # ejecuta las pruebas
make build    # compila bin/copy-count
```

Las pruebas incluyen una impresora SNMP simulada, así que no necesitas hardware para contribuir al código.

Antes de enviar un cambio, ejecuta:

```
go vet ./...
make test
```

El CI de GitHub ejecuta `go vet`, las pruebas y la compilación para Windows, macOS y Linux. Tu cambio debe pasar esas comprobaciones.

## Estructura del proyecto

| Carpeta | Contenido |
|---|---|
| `cmd/copy-count` | Punto de entrada y opciones de la línea de comandos. |
| `internal/store` | Base de datos SQLite (impresoras y lecturas). |
| `internal/snmpclient` | Lectura de contadores por SNMP v2c y perfiles. |
| `internal/snmpmock` | Impresora SNMP simulada para pruebas y el comando `mock`. |
| `internal/poller` | Lecturas periódicas. |
| `internal/summary` | Cálculo de copias por día. |
| `internal/export` | Exportación a Excel. |
| `internal/web` | Servidor HTTP y panel (`static/index.html`). |
| `docs` | Documentación para usuarios. |

## Pull requests

1. Crea una rama desde `main` con un nombre descriptivo, por ejemplo `docs/guia-impresoras`.
2. Haz commits pequeños y con mensajes claros, en el idioma que prefieras. Explica el *porqué* en el cuerpo si no es evidente.
3. Añade o actualiza pruebas cuando cambies el comportamiento.
4. Actualiza la documentación afectada (README, guía de usuario o compatibilidad).
5. Abre el pull request, completa la plantilla y describe cómo lo probaste.

Si cambias los OID o perfiles de una impresora real, incluye la prueba que hiciste (ver [cómo verificar una impresora](docs/compatibilidad.md#cómo-verificar-una-impresora)).

## Estilo

- Código Go formateado con `gofmt`.
- Nombres y comentarios claros. Los comentarios de paquete y de API pueden estar en español o en inglés; sé consistente dentro del archivo.
- Evita dependencias nuevas salvo que sean necesarias. El binario debe seguir siendo único y sin instalación.

## Qué no hacemos por ahora

- Instaladores nativos o icono en la bandeja del sistema.
- Autenticación o acceso remoto seguro al panel.

Si quieres trabajar en algo de esta lista, abre un issue para coordinarlo.

## Código de conducta

Participar en el proyecto implica aceptar el [código de conducta](CODE_OF_CONDUCT.md).

## Licencia

Al contribuir, aceptas que tu aporte se publique bajo la [licencia MIT](LICENSE) del proyecto.

## Añadir o corregir un perfil de impresora

La forma más fácil es generarlo: `copy-count profile -walk volcado.txt -color N -mono N` (guía en [docs/perfiles-comunitarios.md](docs/perfiles-comunitarios.md)); CI valida `profiles.json` con `copy-count profile -check`.

Los perfiles están en `internal/profiles/profiles.json` (un objeto por familia). Campos: `id`, `name`, `vendor`, `enterprise` (número de empresa de `sysObjectID`, `1.3.6.1.4.1.N`), `match` (expresiones regulares opcionales sobre el modelo para separar familias del mismo fabricante), `oidTotal` (opcional; por defecto `prtMarkerLifeCount`), `oidColor`, `oidMono`, `verified` y `notes`. Marca `verified: true` solo tras la prueba descrita en `docs/compatibilidad.md`, y añade un caso a `internal/profiles/profiles_test.go`. Para probar sin impresora usa `snmpmock` (ver `internal/snmpclient/detect_test.go`).

## Traducciones

El panel usa el español como idioma base: los textos están en español en `internal/web/static/index.html` y en el JS. Cada idioma es un archivo `internal/web/static/lang/XX.json` que asigna a cada texto en español su traducción (`"Guardar": "Save"`). Los textos con datos variables llevan `{}` en el mismo orden (`"Leídos {}: {} nuevos": "Read {}: {} new"`). Lo que no está traducido se muestra en español.

Para añadir un idioma:

1. Copia `lang/en.json` a `lang/XX.json` (código de idioma de dos letras) y traduce los valores.
2. Agrega `XX: 'Nombre'` a `LANGS` en `static/i18n.js` y `"XX"` a `langs` en `internal/web/i18n_test.go`.
3. Si añades textos nuevos al panel en español, agrégalos también a todos los `lang/*.json`; `go test ./internal/web` avisa de lo que falte respecto al inglés.

Los correos, los archivos de Excel y los registros siguen en español por ahora.
