# Despliegue y operación (Go + PostgreSQL + Vue 3)

| Pieza | Servicio | Carpeta |
|---|---|---|
| Cliente (Vue 3 + Vite) | Vercel | `web/` (reescribe `/api/*` a la API) |
| API (Go 1.26, Docker) | Render | `api/` (definida en `render.yaml`) |
| Base de datos | PostgreSQL | Render Postgres, Neon o Supabase Postgres (`DATABASE_URL`) |
| Archivos privados | Supabase Storage | Bucket privado `copernico-private` |

## Antes de desplegar
- El historial previo de Git expuso una antigua URI de MongoDB Atlas y un `JWT_SECRET` (además de antiguos JWT en `requests/*.http`, hoy eliminados de `HEAD` pero presentes en el historial). **Rota el `JWT_SECRET` y cualquier credencial reutilizada de Atlas/Supabase** antes de abrir el servicio a usuarios reales.
- Nunca uses contraseñas débiles de desarrollo local (como `1234`) fuera de tu equipo; usa credenciales aleatorias fuertes en `DATABASE_URL` y `JWT_SECRET`.
- El stack anterior (Express + MongoDB + React) sigue disponible en el tag `pre-go-vue-migration`.

## 1. PostgreSQL
1. Crea una base de datos PostgreSQL (p. ej. `copernico`) con usuario dedicado y contraseña fuerte.
2. El esquema SQL (`api/internal/platform/pg/schema.sql`) se aplica automáticamente de forma idempotente al arrancar la API.
3. Configura `DATABASE_URL` (`postgres://usuario:clave@host:5432/copernico?sslmode=require`).

## 2. Supabase Storage
1. Crea un bucket privado (`Public` desactivado) llamado `copernico-private`.
2. Configura `SUPABASE_URL` y `SUPABASE_SERVICE_ROLE_KEY` **solo en Render** (nunca en Vercel ni en variables `VITE_*`).

## 3. Render (`api/`)
1. *New → Blueprint* y selecciona el repositorio. `render.yaml` configura `runtime: docker`, `dockerContext: ./api`, `dockerfilePath: ./api/Dockerfile`, `healthCheckPath: /api/health/ready`, `NODE_ENV=production` y `TRUST_PROXY=2`.
2. Define `DATABASE_URL`, `FRONTEND_URL`, `SUPABASE_URL` y `SUPABASE_SERVICE_ROLE_KEY`. `JWT_SECRET` se genera automáticamente (cambiarlo cierra todas las sesiones).

## 4. Vercel (`web/`)
1. Importa el repositorio con **Root Directory = `web`**.
2. **No definas `VITE_API_URL`**: el cliente llama a `/api` del mismo origen y `web/vercel.json` lo reescribe a Render.
3. Confirma que `destination` en `web/vercel.json` coincide con tu URL pública de Render.

## 5. Verificación posterior al despliegue
- `GET /api/health` → `200` y `GET /api/health/ready` → `200`.
- Recargar `/login` o `/dashboard` no devuelve `404`.
- Cookie `copernico_session` llega con `HttpOnly`, `Secure` y `SameSite=Lax`.
- Respuestas `/api/*` incluyen `Cache-Control: no-store`.
- Rate limit en login: 20 fallos en 15 min desde la misma IP devuelven `429 RATE_LIMITED` sin bloquear otra red.
- Subida de un documento de ~9 MB desde el dominio de Vercel (si responde `413`, la reescritura limita el cuerpo y requerirá subida directa firmada a Supabase).
- Flujo completo: registro → cita → confirmación → chat → vídeo YouTube con progreso offline → descarga firmada → logout (revoca sesión y limpia cola local).

## 6. Datos demo
Solo en bases con sufijo `_demo` o `_test` (el comando rechaza `NODE_ENV=production`):
```bash
cd api
DATABASE_URL="postgres://usuario:clave@host:5432/copernico_demo?sslmode=disable" DEMO_PASSWORD="Clave-Fuerte-Demo-2026" go run ./cmd/seed
```
Para promover un usuario a administrador, cambia `role` a `'admin'` en la tabla `users`.
