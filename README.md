# Grippy

Grippy is a Go backend service for user authentication, to-do management, and user profile updates with avatar storage support.

## Features

- User registration and login with JWT access tokens and refresh token cookies
- Personal to-do CRUD operations behind authentication
- Calendar and profile views in the Next.js web frontend
- User profile update and avatar upload
- PostgreSQL database for persistent storage
- Redis for session and refresh token storage
- AWS S3-compatible avatar storage support

## Requirements

- Go 1.26.1
- PostgreSQL
- Redis
- AWS S3 or compatible storage for avatar uploads (optional)
- Docker and Docker Compose (optional, recommended for local development)

## Environment Variables

Create a `.env` file in the project root with the following values:

```env
ADDR=localhost
PORT=8080
SECRET_KEY=your_jwt_secret_key

POSTGRES_HOST=localhost
POSTGRES_PORT=5432
POSTGRES_USER=postgres
POSTGRES_PASSWORD=postgres
POSTGRES_DB=Grippy

REDIS_HOST=localhost
REDIS_PORT=6379

AWS_ACCESS_KEY_ID=your_access_key
AWS_SECRET_ACCESS_KEY=your_secret_key
AWS_REGION=your_region
AWS_BUCKET_NAME=your_bucket_name
AWS_ENDPOINT_URL=https://s3.your-provider.com

# Comma-separated browser origins allowed to call the API directly.
# Not needed when the frontend proxies requests server-side.
CORS_ALLOWED_ORIGINS=http://localhost:3000,https://grippy.work.gd
```

> Note: `AWS_ENDPOINT_URL` can be left empty when using AWS S3. For S3-compatible services, set it accordingly.

## Running Locally

### Using Docker Compose

```bash
docker compose -f docker-compose.yml -f docker-compose.local.yml --env-file .env.prod up -d --build
```

This starts PostgreSQL, Redis, runs the migrations, and exposes the API at
[http://localhost:8080](http://localhost:8080). The local overlay enables debug
mode (non-secure refresh cookie over HTTP) and allows
`http://localhost:3000` for the separate frontend. The base
`docker-compose.yml` alone does not publish a host port; use the overlay for
local development.

### Running with Go

```bash
go run ./cmd/app
```

Or build and run the binary:

```bash
go build -o grippy ./cmd/app
./grippy
```

## Frontend

The web app is a separate repository:
[`m0nt1g3m/GrippyWebsite`](https://github.com/m0nt1g3m/GrippyWebsite).

It runs on [http://localhost:3000](http://localhost:3000) and proxies `/api/v1/*`
to this backend on `http://localhost:8080` by default. See the frontend README
for local setup, Docker, and EdgeProxy deployment.

The frontend needs the `GET /api/v1/todo/list` endpoint to display tasks.

## Database Migrations

Use the provided `Taskfile.yml` tasks:

```bash
task migrate_up
task migrate_down
```

To create a new migration:

```bash
task create_migration
```

## Notes

- The app loads `.env` automatically when present.
- The server defaults to `localhost:8080` if `ADDR` or `PORT` are not set.
- `SECRET_KEY` is required for JWT generation.

## [License](LICENSE)
