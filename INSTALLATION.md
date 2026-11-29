# Installation

Kiusan is a single static binary with everything embedded. The easiest ways to run it are Docker or building from source and running it directly. Either way, all of its data lives in one **data dir** (default: the directory it is run from), wich contains the `kiusan.yaml` config file and the database file, if the default SQLite backend is used.

## Contents

- [Docker](#docker)
- [Manual](#manual)
- [Configuration](#configuration)
- [Email](#email)
- [Choosing a database backend](#choosing-a-database-backend)


## Docker

The image is based on `alpine` and is published as `ghcr.io/subjut/kiusan` for amd64 and arm64, tagged with the version (e.g. `v0.5.0`) and `latest`. The versioned tags make it easy to roll back to a known-good release if a newer image breaks something.


### Data directory and permissions

Inside the container, Kiusan runs as the non-root user `kiusan` (uid `1000`, gid `1000`) and expects the data dir in `/data`.

The image's entrypoint takes care of the data dir's ownership on every start: it briefly runs as root, makes sure the data dir exists and is owned by the run user, and only then drops down to that user. So a fresh named volume, a bind-mounted directory in any starting ownership, and a directory Docker creates for you on mount all end up writable.

If you want to **bind mount** the data dir into the container with permissions from a specific host user, set `KIUSAN_UID` and `KIUSAN_GID` to the host user's uid and gid. The entrypoint script takes care of running kiusan in the container with these ids so there are no permission conflicts. Beware that these environment variables are only used by docker and not Kiusan itself. So there are no corresponding entries in the configuration file.

To back up an installation with the default SQLite backend, copy the contents of the data dir; with an external database, back up the database itself and the `kiusan.yaml` config file in the data dir.


### Docker Compose

A minimal setup with the default SQLite backend looks like this:

```yaml
services:
  kiusan:
    image: ghcr.io/subjut/kiusan:latest
    ports:
      - "8080:8080"
    environment:
      KIUSAN_BASE_URL: https://your.domain
    volumes:
      - data:/data
    restart: unless-stopped

volumes:
  data:
```

`docker compose up -d`, then open <http://localhost:8080>.

Set `KIUSAN_BASE_URL` to the domain you serve Kiusan on. It is used to construct the links for the meetings and voting polls. A value starting with `https://` additionally marks the response cookies as `Secure`.

The repository ships a ready-to-use [`docker-compose.yml`](docker/docker-compose.yml) that uses the above setup with additional comments for Postgres. Compose reads a `.env` file next to the compose file for variable substitution: while a variable is set there, the base URL, the mail backend, the uid/gid hint, and the (commented-out) database block take their values from it, and the [`docker/.env.example`](docker/.env.example) file is the template for it — while a variable is unset, the compose file's own fallbacks apply.

If you wish to use another database backend, you need to add another service and set the appropirate [environment variables](#configuration). Here is an example for **Postgres**:

```yaml
services:
  kiusan:
    image: ghcr.io/subjut/kiusan:latest
    ports:
      - "8080:8080"
    environment:
      KIUSAN_BASE_URL: https://your.domain
      KIUSAN_STORE: postgres
      KIUSAN_DB_HOST: db
      KIUSAN_DB_USER: kiusan
      KIUSAN_DB_PASSWORD: secret
      KIUSAN_DB_NAME: kiusan
      KIUSAN_DB_SSLMODE: disable
    volumes:
      - data:/data
    restart: unless-stopped
    depends_on:
      - db

  db:
    image: postgres:17-alpine
    environment:
      POSTGRES_USER: kiusan
      POSTGRES_PASSWORD: secret
      POSTGRES_DB: kiusan
    volumes:
      - pgdata:/var/lib/postgresql/data

volumes:
  data:
  pgdata:
```

If you use an already running database backend, be aware that you need to create the database referenced by `KIUSAN_DB_NAME` manually before starting Kiusan. It only creates the tables, not the database itself.

For MySQL or MariaDB, set `KIUSAN_STORE: mysql` or `mariadb` and adjust the db section:

```yaml
  db:
    image: mysql:8
    environment:
      MYSQL_USER: kiusan
      MYSQL_PASSWORD: secret
      MYSQL_DATABASE: kiusan
    volumes:
      - mydata:/var/lib/mysql
```

For MariaDB use the image `mariadb:11` and the `MARIADB_*` equivalents of the
environment variables.

If you use a non-standard db port also set `KIUSAN_DB_PORT`.


### Plain Docker

The same setup as a `docker run`:

```sh
docker run -d \
  --name kiusan \
  --restart unless-stopped \
  -p 8080:8080 \
  -e KIUSAN_BASE_URL=https://your.domain \
  -v kiusan-data:/data \
  ghcr.io/subjut/kiusan:latest
```

Set `KIUSAN_BASE_URL` to the domain you serve Kiusan on. It is used to construct the links for the meetings and voting polls. A value starting with `https://` additionally marks the response cookies as `Secure`.


## Manual

Building Kiusan needs Go 1.26+:

```sh
go build -o kiusan .
./kiusan
```

On first run it creates the config file `kiusan.yaml` and the SQLite database file `meetings.db` in the same directory as the `kiusan` binary itself. To separate the binary from the data dir, point `KIUSAN_DATA_DIR` somewhere stable:

```sh
KIUSAN_DATA_DIR=/var/lib/kiusan ./kiusan
```

Run it under whatever service manager you like; it listens on `:8080` (configurable, see below).


### Running it as a systemd service

It's recommended to give Kiusan its own user and keep the data dir apart from the binary:

```sh
useradd --system kiusan
mkdir -p /var/lib/kiusan
chown kiusan:kiusan /var/lib/kiusan
```

`/etc/systemd/system/kiusan.service`:

```ini
[Unit]
Description=Kiusan
After=network.target

[Service]
User=kiusan
Environment=KIUSAN_DATA_DIR=/var/lib/kiusan
ExecStart=/usr/local/bin/kiusan
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

Then `systemctl daemon-reload` and `systemctl enable --now kiusan`.


## Configuration

Settings have the following precedence with 1. being the highest:

1. the environment variables `KIUSAN_*`,
2. `kiusan.yaml` in the data dir,
3. the built-in default.

Values provided by the environment are also **written into the settings file** on every start, so removing an environment variable does not undo the setting. Additionally, you need to edit `kiusan.yaml` or set the environment variable to something new once.

The file is created on first run (mode `0600`) and carries the auto-generated CSRF secret, so a fresh install works without configuring a single key.

| Variable | File key | Default | What it does |
| --- | --- | --- | --- |
| `KIUSAN_PORT` | `port` | `8080` | The TCP port the app listens on. |
| `KIUSAN_BASE_URL` | `base_url` | *(empty — the request's scheme + host)* | The public URL of the installation, needed for poll links. A value starting with `https://` additionally marks the response cookies as `Secure`. |
| `KIUSAN_SECRET` | `secret` | *(generated once on first run)* | The CSRF signing secret. Should be persistent across restarts. |
| `KIUSAN_DEV` | `dev` | off | Development mode: template changes are picked up without a restart, template parse errors are logged. |
| `KIUSAN_STORE` | `store` | `sqlite` | The storage backend: `sqlite`, `mysql`, `mariadb`, or `postgres`. |
| `KIUSAN_DB_HOST` | `db.host` | `127.0.0.1` | The database host. IP or hostname. Required for MySQL/MariaDB/Postgres. |
| `KIUSAN_DB_PORT` | `db.port` | `3306` (mysql/mariadb), `5432` (postgres) | The database port. |
| `KIUSAN_DB_USER` | `db.user` | *(required for MySQL/MariaDB/Postgres)* | The database user. |
| `KIUSAN_DB_PASSWORD` | `db.password` | *(empty)* | The database password. |
| `KIUSAN_DB_NAME` | `db.name` | `meetings.db` | sqlite: the data file's name in the data dir. MySQL/MariaDB/Postgres: the database name (the database itself must already exist; Kiusan auto-creates the tables). |
| `KIUSAN_DB_SSLMODE` | `db.sslmode` | `disable` | The postgres SSL mode (postgres only). |
| `KIUSAN_FINISHED_TTL` | `finished_ttl` | `6` | Time in months (`1`–`120`) until it's deleted after a poll ends or it was closed. |
| `KIUSAN_SMTP_HOST` | `smtp.host` | *(none — email off)* | The SMTP relay's host. The mail feature (and the forms' email fields) is off while this and `KIUSAN_SMTP_FROM` are unset. |
| `KIUSAN_SMTP_PORT` | `smtp.port` | `587` | The SMTP relay's port. |
| `KIUSAN_SMTP_USER` | `smtp.user` | *(empty)* | The SMTP user for authentication. Optional for open relays. |
| `KIUSAN_SMTP_PASSWORD` | `smtp.password` | *(empty)* | The SMTP password. |
| `KIUSAN_SMTP_FROM` | `smtp.from` | *(none — email off)* | The sender email address. |
| `KIUSAN_SMTP_SSL` | `smtp.ssl` | `starttls` | The transport protocol: `starttls`, `implicit` (direct TLS, port 465), `insecure` (no transport encryption). |
| `KIUSAN_DATA_DIR` | *(env only)* | `.` | The data dir for the config file and the sqlite file. |


## Email

Kiusan can send confirmation and notification emails through an external SMTP relay. The feature is off until both a relay host (`KIUSAN_SMTP_HOST`) and a sender address (`KIUSAN_SMTP_FROM`) are configured.

While it is on, both forms (meeting and vote) show an optional **Email** field and an opt-in checkbox **"Email me when a respondent adds or edits an answer"**:

- On creating a poll (and on an edit that adds or changes the address), the address gets a confirmation mail with the respondent and the admin link.
- With the checkbox set, the address is notified while a respondent adds or edits an answer (the organizer's own answer, submitted through the admin link, is not notified).

Mails are sent asynchronously, and a delivery failure is logged, not shown: a dead relay never blocks or fails a submission. While the relay is unconfigured, the email fields (and the polls' contact line on their pages) are hidden, and a stored address is kept through edits.

> **Deliverability note:** mail from a personal domain without SPF/DKIM records is likely to land in recipients' spam folders or doesn't get delivered at all. Use a relay that signs its outgoing mail, or set up SPF/DKIM for the sender domain.


## Choosing a database backend

- **SQLite** (default): embedded, using a single file and doesn't require a separate service, so is lighter on resources. For self hosted installations with only a few users that's fine.
- **PostgreSQL**: if you expect heavy usage with lots of concurrent polls, this is the better choice.
- **MySQL / MariaDB**: the same as PostgreSQL.
