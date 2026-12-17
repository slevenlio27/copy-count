# Usar Copy Count desde el celular (app instalable)

El panel es una **PWA**: se puede añadir a la pantalla de inicio del móvil y abre como una app (sin barra del navegador). Los datos siempre se leen del equipo donde corre Copy Count; el celular solo muestra el panel.

## 1. Que el celular llegue al panel

Por defecto Copy Count solo escucha en `localhost` (ese mismo equipo). Para abrirlo desde el celular:

1. Inicia Copy Count escuchando en la red local con la opción `-addr`, p. ej. `copy-count -addr 0.0.0.0:8080`.
2. **Activa la contraseña** (usuarios) en Ajustes: ya no estás en modo solo-local y cualquiera en tu Wi-Fi podría ver los datos.
3. Averigua la IP del equipo (p. ej. `192.168.1.20`) y abre `http://192.168.1.20:8080` en el celular, conectado al mismo Wi-Fi.
4. Si no abre, permite el puerto en el cortafuegos del equipo.

## 2. Instalar

- **Android (Chrome):** menú ⋮ → *Instalar app* o *Añadir a pantalla de inicio*.
- **iPhone/iPad (Safari):** botón Compartir → *Añadir a pantalla de inicio*.

## 3. Limitaciones sobre `http://` en la red local

Los navegadores solo activan el *service worker* (la parte que guarda el cascarón del panel para abrir más rápido) en **contextos seguros**: `https://` o `http://localhost`. Una dirección como `http://192.168.1.20:8080` **no** lo es. Consecuencias:

| Acceso | Añadir a pantalla de inicio | Service worker (caché) | Se instala como app completa |
|---|---|---|---|
| `http://localhost` (mismo equipo) | Sí | Sí | Sí |
| `http://192.168.x.x` (celular en LAN) | Sí, como acceso directo (iOS: abre como app; Android: acceso directo del navegador) | No | No |
| `https://…` con certificado válido | Sí | Sí | Sí |

Con http en LAN todo el panel funciona igual; solo se pierde la instalación «completa» de Android y el arranque desde caché. **Sin conexión con el equipo, el panel no muestra datos en ningún caso**: los datos nunca se guardan en el celular.

## 4. Si quieres la instalación completa (HTTPS)

Opciones, de más simple a más trabajosa:

- **Túnel o proxy con HTTPS** delante de Copy Count: por ejemplo [Tailscale](https://tailscale.com) (`tailscale serve` da una URL `https://` con certificado válido solo para tus dispositivos) o un proxy inverso como Caddy con un nombre de dominio propio.
- **Certificado local con [mkcert](https://github.com/FiloSottile/mkcert)** en un proxy inverso, instalando su CA en el celular.
- En Android Chrome, solo para pruebas: `chrome://flags/#unsafely-treat-insecure-origin-as-secure` con la dirección `http://192.168.x.x:8080`.

Copy Count no termina TLS por sí mismo; usa uno de los proxies anteriores.

## 5. Privacidad: qué guarda el service worker

Solo archivos del panel (HTML, JavaScript, idiomas, iconos). **Nunca** se cachea `/api/*`: ni datos de impresoras, ni sesión, ni exportaciones. Tras actualizar Copy Count, el panel usa la versión nueva en cuanto hay conexión (estrategia «red primero»).
