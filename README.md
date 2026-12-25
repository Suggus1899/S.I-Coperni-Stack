# Copérnico Academy

Plataforma de tutorías académicas construida con **Go 1.26** (`api/`) y **Vue 3 + Vite 6** (`web/`), sobre **PostgreSQL** y **Supabase Storage** privado.

> El stack anterior (Express + React) permanece recuperable en la etiqueta de Git `pre-go-vue-migration`.

## Arquitectura

```text
Navegador (Vue 3)
  │  HTTPS
  ▼
Vercel: web/ (SPA estática, reescribe /api/* hacia Render)
  │  /api/* con cookie HttpOnly (copernico_session)
  ▼
Render: api/ (Go 1.26, Docker, net/http, JWT HS256)
  ├── PostgreSQL (esquema SQL automático, transacciones ACID)
  └── Supabase Storage (bucket privado, URLs firmadas de 5 min)
```

Los vídeos no se alojan: se reproducen desde YouTube (`youtube-nocookie.com`).

## Estructura del repositorio

```text
Copernico/
├── api/                         Backend Go 1.26
│   ├── cmd/
│   │   ├── api/                 Servidor HTTP (graceful shutdown, timeouts)
│   │   └── seed/                Seed demo seguro (solo sufijo _demo/_test)
│   ├── internal/
│   │   ├── config/              Validación pura de variables de entorno
│   │   ├── platform/            pg (esquema SQL, pool, transacciones), storage (Supabase/fake), filetypes (magic bytes)
│   │   ├── httpx/               Middlewares, CORS, OriginCheck, TRUST_PROXY, rate limit, JWT
│   │   ├── access/              Reglas de acceso estudiante ↔ tutor
│   │   ├── auth/                Registro, login, signout (sessionVersion), cambio de correo/clave, baja
│   │   ├── users/               Directorio de tutores, CRUD admin, avatar y documentos privados
│   │   ├── appointments/        Citas con transacción y scheduleVersion
│   │   ├── videos/              CRUD de vídeos YouTube y visibilidad
│   │   ├── videoprogress/       Progreso idempotente (TTL 7d) y actualización de ProgressTracking
│   │   ├── messages/            Mensajería estudiante ↔ tutor
│   │   ├── notifications/       Notificaciones in-app y respuestas
│   │   ├── notes/               Notas personales y compartidas
│   │   ├── server/              Router completo y suite de integración
│   │   └── testutil/            Helper de PostgreSQL aislado para pruebas
│   ├── Dockerfile               Multi-stage estático, usuario no-root, healthcheck
│   └── go.mod / go.sum
├── web/                         Cliente Vue 3 + TypeScript + Vite 6
│   ├── src/
│   │   ├── assets/              Imágenes e iconos
│   │   ├── components/          Layout, SidebarMenu accesible, YouTubePlayer, VideoProgressTracker, archivos
│   │   ├── composables/         useSession, useTheme, usePolling
│   │   ├── router/              Rutas y guards por sesión y rol
│   │   ├── services/            axiosConfig, apiError, appointments, videoProgressQueue (+ tests)
│   │   ├── styles/              Design system, tema claro/oscuro y estilos por vista
│   │   ├── types/               Contratos TypeScript
│   │   └── views/               Vistas públicas, cuenta, estudiante, tutor y admin
│   ├── vercel.json              Build y reescritura /api/* → Render
│   ├── vite.config.ts
│   └── package.json
├── .github/workflows/ci.yml     CI: go vet, go test -race, smoke, Docker y build Vue
├── docker-compose.yml           Entorno local: PostgreSQL + api + web
├── render.yaml                  Blueprint Render (runtime: docker → ./api)
├── .env.example                 Plantilla de variables de entorno de la API
├── DEPLOY.md                    Guía de despliegue en producción
└── LICENSE                      Apache License 2.0
```

## Arranque rápido

### Con Docker
```bash
docker compose up --build
```
- Cliente: `http://localhost:5173`
- API: `http://localhost:4002/api/health`

### Sin Docker
Requisitos: **Go 1.26**, **Node.js 24** (ver `.nvmrc`), **pnpm 11** y **PostgreSQL**.

```bash
# API (desde api/)
cd api
go run ./cmd/api

# Cliente (desde web/)
cd web
pnpm install
pnpm run dev
```

Copia `.env.example` a `.env` en la raíz (y nunca subas `.env` a Git). Para archivos privados define `SUPABASE_URL` y `SUPABASE_SERVICE_ROLE_KEY`; sin ellas las subidas responden `503 STORAGE_NOT_CONFIGURED`.

## Pruebas y verificación

```bash
# API Go (desde api/)
go vet ./...
go test -race -count=1 ./...
# Con PostgreSQL real para ejecutar la suite de integración:
TEST_DATABASE_URL="postgres://postgres:tu_clave@127.0.0.1:5432/copernico_test?sslmode=disable" go test -race -count=1 ./...
go build ./cmd/api ./cmd/seed

# Cliente Vue 3 (desde web/)
pnpm test
pnpm run build   # ejecuta vue-tsc --noEmit, tsc node y vite build
```

## Seed demo (solo desarrollo/pruebas)
```bash
cd api
DATABASE_URL="postgres://postgres:tu_clave@127.0.0.1:5432/copernico_demo?sslmode=disable" DEMO_PASSWORD="Una-Clave-Segura-2026" go run ./cmd/seed
```

## Fuera de esta versión
- Endpoints HTTP de `/api/materials` y `/api/progress` (no tenían UI en la versión anterior; `videoprogress` sí mantiene la actualización interna de `ProgressTracking`).
- Módulos experimentales no montados (`assignment`, `report`, `availability`, `course` CRUD).
- Recuperación de contraseña por correo y editor visual de cursos.
- Rate limiters en memoria: mantener 1 instancia de la API hasta moverlos a un almacén compartido.

## Licencia
Apache License 2.0 — ver [LICENSE](LICENSE).
