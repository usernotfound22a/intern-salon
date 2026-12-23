# seve

Copy the example environment file, start Postgres and Mailpit, then run the API from this directory:

```sh
cp .env.example .env
docker compose up -d
go run ./cmd/seve
```

On Windows PowerShell:

```powershell
Copy-Item .env.example .env
docker compose up -d
go run ./cmd/seve
```

The server reads `.env` from the working directory. A variable already set in the shell is used as-is. `.env` stays untracked.
 