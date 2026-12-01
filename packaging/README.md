# Empaquetado y publicación

Los instaladores se generan solos al subir una etiqueta `vX.Y.Z` (workflow `.github/workflows/release.yml`).

| Plataforma | Qué se publica |
|---|---|
| Linux (amd64/arm64) | `.tar.gz`, `.deb`, `.rpm`. Los paquetes instalan y activan un servicio systemd (`copy-count.service`), panel en http://127.0.0.1:8080 |
| macOS (amd64/arm64) | `.tar.gz` con el binario y `extras/launchd/com.copycount.plist` (arranque al iniciar sesión) |
| Windows (amd64/arm64) | `.zip` y instalador `*_setup.exe` (Inno Setup, sin permisos de administrador, opción "iniciar con Windows") |
| Todos | `checksums.txt` (SHA-256); cada instalador de Windows lleva su `.sha256` |

## Publicar una versión
```
git tag v0.1.0 && git push origin v0.1.0
```

## Probar en local sin publicar
```
go install github.com/goreleaser/goreleaser/v2@latest
goreleaser release --snapshot --clean --skip=publish   # resultado en dist/
```
El instalador de Windows solo se genera en CI (necesita Inno Setup en Windows).

## Notas
- Los binarios de macOS no están firmados ni notarizados: la primera vez macOS pedirá confirmar (clic derecho > Abrir).
- El `.exe` de Windows no está firmado: SmartScreen puede avisar.
- El binario de Windows es de "ventana" (sin consola), por lo que `-version` no imprime nada allí.
