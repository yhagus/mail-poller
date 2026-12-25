# Deployment

Mail Poller is one process that keeps all its data in one SQLite file. It serves the API and the dashboard over plain HTTP, and is meant to run behind a reverse proxy that adds HTTPS. Run one instance per data file.

- [Settings](#settings)
- [HTTPS behind a reverse proxy](#https-behind-a-reverse-proxy)
- [Trusted proxies](#trusted-proxies)
- [Read timeout of the proxy](#read-timeout-of-the-proxy)
- [Private certificate authorities](#private-certificate-authorities)
- [Backup and restore](#backup-and-restore)
- [Upgrades](#upgrades)
- [Changing the secrets](#changing-the-secrets)
- [Without Docker](#without-docker)
- [Monitoring](#monitoring)

## Settings

All settings are environment variables. An empty one counts as not set. The service doesn't start with a missing or invalid setting, and says which one it is.

| Variable | Default | Meaning |
| --- | --- | --- |
| `MAIL_POLLER_ADMIN_PASSWORD` | required | The password for the dashboard, at least 12 characters. |
| `MAIL_POLLER_ENCRYPTION_KEY` | required | The key that encrypts the Mailbox passwords: 32 random bytes as base64, from `openssl rand -base64 32`. |
| `MAIL_POLLER_LISTEN_ADDR` | `127.0.0.1:8080` | The address and port to listen on. `:8080` means all network interfaces. |
| `MAIL_POLLER_DATA_PATH` | `mail-poller.db` in the working directory | The data file. It is created when missing, its folder isn't. |
| `MAIL_POLLER_TRUSTED_PROXIES` | none | IP addresses or CIDR ranges of the reverse proxies in front of the service, separated by commas. See [Trusted proxies](#trusted-proxies). |
| `MAIL_POLLER_CA_FILE` | none | A PEM file with certificate authorities to trust besides the system's, for connections to mail servers. See [Private certificate authorities](#private-certificate-authorities). |

The Docker image sets two of them: `MAIL_POLLER_LISTEN_ADDR` to `:8080` and `MAIL_POLLER_DATA_PATH` to `/data/mail-poller.db`. Leave these as they are, and decide who can reach the service with the address you publish the port on. `--publish 8080:8080` without an address opens it to the whole network, over plain HTTP.

The image runs as user and group 65532. A new named volume gets the right owner by itself. A folder of the host that you mount on `/data` must belong to that user: `chown 65532:65532 folder`.

## HTTPS behind a reverse proxy

This example runs the service behind [Caddy](https://caddyserver.com), which gets and renews the certificate for `mail-poller.example.com` by itself. It uses the names from the [quick start](../README.md#quick-start), so it takes over the data of a service that you started there. Remove that container first, with `docker rm --force mail-poller`.

Put these files in a new folder, together with `mail-poller.env` from the quick start. The clone has a `compose.yaml` of its own.

`compose.yaml`:

```yaml
services:
  mail-poller:
    image: ghcr.io/yhagus/mail-poller:latest
    container_name: mail-poller
    restart: unless-stopped
    stop_grace_period: 30s
    env_file: mail-poller.env
    environment:
      MAIL_POLLER_TRUSTED_PROXIES: 172.30.80.10
    volumes:
      - data:/data
    networks:
      - proxy

  caddy:
    image: caddy:2
    restart: unless-stopped
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - ./Caddyfile:/etc/caddy/Caddyfile:ro
      - caddy-data:/data
    networks:
      proxy:
        ipv4_address: 172.30.80.10

networks:
  proxy:
    ipam:
      config:
        - subnet: 172.30.80.0/24

volumes:
  data:
    name: mail-poller-data
  caddy-data:
```

`Caddyfile`:

```
mail-poller.example.com {
	reverse_proxy mail-poller:8080 {
		transport http {
			read_timeout 180s
		}
	}
}
```

Start both with `docker compose up --detach`. If the volume is there from the quick start, Compose warns that it didn't create it, and uses it.

Only Caddy is reachable from outside. The service publishes no port, and trusts the one address that Caddy has in their network. Choose another subnet when this one is taken.

With another reverse proxy, three things matter: it adds the caller's address to `X-Forwarded-For`, the service [trusts it](#trusted-proxies), and its [read timeout](#read-timeout-of-the-proxy) is long enough. In nginx:

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_read_timeout 180s;
}
```

## Trusted proxies

Behind a proxy, every request comes from the proxy's address. The real address is in the `X-Forwarded-For` header, but any caller can write that header, so the service believes it only from the addresses in `MAIL_POLLER_TRUSTED_PROXIES`.

Without that setting, or with a wrong address in it, all callers look like one:

- The service blocks an address after 20 requests with wrong Client credentials in a minute. One test suite with an old client secret then blocks every other one.
- It does the same after 10 wrong dashboard passwords in 15 minutes. Anybody who can reach the sign-in page can then lock the administrator out.
- The Activity log shows the proxy's address in every entry.

List only the proxies themselves. Whoever has a trusted address can pretend to be any address. With several proxies in a row, list all of them.

The address to list is the one the service sees. When the proxy runs on the host and the service in Docker, that is the gateway of the Docker network, not `127.0.0.1`. To check it, sign in through the proxy from another machine and look at the source address in the Activity log: it must be that machine's. Docker Desktop hides real addresses, so check this on the server.

## Read timeout of the proxy

A Poll is one request that stays open without sending anything until a Message arrives. Set the read timeout of the proxy to 180 seconds.

The longest Poll waits 120 seconds, and its last check can take 30 more, so an answer can take 150 seconds. Many proxies give up earlier, nginx after 60 seconds for example. The test then gets an error from the proxy, such as status 504, instead of a Message or `poll_timeout`. The same goes for the idle timeout of a load balancer on the way.

## Private certificate authorities

The service connects to mail servers only with TLS and a valid certificate, and there is no option to skip that check. When a mail server's certificate comes from your organization's own certificate authority, the connection test fails with the reason `certificate`. Add that authority:

1. Get its certificate as a PEM file, from whoever runs the mail server. The file can hold several. User 65532 must be able to read it: `chmod 644 mail-ca.pem`.
2. Mount it into the container and name it in the settings. With `docker run`:

   ```sh
   --volume "$PWD/mail-ca.pem:/etc/mail-poller/mail-ca.pem:ro" \
   --env MAIL_POLLER_CA_FILE=/etc/mail-poller/mail-ca.pem
   ```

   With Compose, add `./mail-ca.pem:/etc/mail-poller/mail-ca.pem:ro` to `volumes` and the variable to `environment`.
3. Start the service again. It reads the file only when it starts.

The system's authorities stay trusted. The certificate must also be valid for the host name that the Mailbox uses.

## Backup and restore

A backup is two things:

- **The data file**, `/data/mail-poller.db` on the volume. It has the Mailboxes, the Clients and the Activity log. It has no Messages, and Mailbox passwords only in encrypted form.
- **The encryption key**, in `mail-poller.env`. Without it, the Mailbox passwords in the data file can't be read. Keep it apart from the data file, because the two together give access to the Mailboxes.

Don't copy the data file while the service is running: a change during the copy can make the copy unusable. Stop the service for a moment instead:

```sh
docker stop -t 30 mail-poller
docker cp mail-poller:/data/mail-poller.db mail-poller-backup.db
docker start mail-poller
```

Polls that are running then get 10 seconds to finish, and are cut off after that.

To restore a backup:

```sh
docker stop -t 30 mail-poller
docker run --rm --interactive --volume mail-poller-data:/data busybox \
  sh -c 'rm -f /data/mail-poller.db* && cat > /data/mail-poller.db && chmod 600 /data/mail-poller.db && chown -R 65532:65532 /data' \
  < mail-poller-backup.db
docker start mail-poller
```

The service needs the encryption key that it had when the backup was made. On a new machine, run the middle command first, which creates the volume. Then start the service as in the quick start, with the old `mail-poller.env`.

## Upgrades

1. Read the [release notes](https://github.com/yhagus/mail-poller/releases) of the versions in between.
2. Make a [backup](#backup-and-restore).
3. Replace the container. The data is on the volume, so Mailboxes, Clients and the Activity log stay. With `docker run`:

   ```sh
   docker pull ghcr.io/yhagus/mail-poller:latest
   docker stop -t 30 mail-poller
   docker rm mail-poller
   ```

   Then run the `docker run` command that you started it with. With Compose:

   ```sh
   docker compose pull
   docker compose up --detach
   ```

   In a clone, as in the quick start:

   ```sh
   git pull
   docker compose up --build --detach
   ```

When a new version needs another data format, it converts the data file while it starts. An older version doesn't start with a converted file. To go back, restore the backup from before the upgrade.

`latest` is the newest release. To decide yourself when to move to a new minor version, use a tag such as `1.2`. To stay on one release, use its full version, such as `1.2.3`.

## Changing the secrets

- **Dashboard password**: change `MAIL_POLLER_ADMIN_PASSWORD` and replace the container. Whoever is signed in stays signed in until the session ends, 12 hours after signing in.
- **Encryption key**: there is no way to change or recover it without losing the Mailbox passwords. With a new key, everything else stays, but Polls fail with `mailbox_password_unreadable` until the administrator has entered the password of every Mailbox again. Bookmarks taken with the old key stop working.
- **Client secrets**: replace them in the dashboard. No restart is needed.

`docker start` keeps the settings that the container was created with. After a change in `mail-poller.env`, remove the container and run it again, or use `docker compose up --detach`. Avoid quotes and `$` in that file, because `docker run` and Compose read them differently.

## Without Docker

Each [release](https://github.com/yhagus/mail-poller/releases) has binaries for Linux, macOS and Windows, for amd64 and arm64. A binary holds everything, the dashboard included. On Linux with systemd:

1. Download the archive for your system together with `checksums.txt`, check it and install the binary. Fill in the version:

   ```sh
   version=v1.2.3
   name=mail-poller_${version}_linux_amd64
   curl --fail --location --remote-name-all \
     "https://github.com/yhagus/mail-poller/releases/download/$version/{$name.tar.gz,checksums.txt}"
   sha256sum --check --ignore-missing checksums.txt
   tar -xzf "$name.tar.gz"
   sudo install "$name/mail-poller" /usr/local/bin/
   ```

2. Create the settings as in the [quick start](../README.md#quick-start), and move them to where only root can read them:

   ```sh
   sudo install --mode 600 mail-poller.env /etc/mail-poller.env
   ```

3. Create `/etc/systemd/system/mail-poller.service`:

   ```ini
   [Unit]
   Description=Mail Poller
   Wants=network-online.target
   After=network-online.target

   [Service]
   DynamicUser=yes
   StateDirectory=mail-poller
   Environment=MAIL_POLLER_DATA_PATH=/var/lib/mail-poller/mail-poller.db
   EnvironmentFile=/etc/mail-poller.env
   ExecStart=/usr/local/bin/mail-poller
   Restart=on-failure
   TimeoutStopSec=30

   [Install]
   WantedBy=multi-user.target
   ```

4. Start it with `sudo systemctl enable --now mail-poller`.

It listens on `127.0.0.1:8080`, for a reverse proxy on the same machine. With that, `MAIL_POLLER_TRUSTED_PROXIES` is `127.0.0.1`. Everything above about proxies applies here too.

For a backup, stop the service and copy the data file. With the `sqlite3` program you can also copy it while the service runs:

```sh
sudo sqlite3 /var/lib/mail-poller/mail-poller.db ".backup mail-poller-backup.db"
```

To upgrade, make a backup, install the new binary over the old one and run `sudo systemctl restart mail-poller`.

## Monitoring

`GET /api/v1/health` needs no credentials, and answers with status 200 while the service is running. The image has no `HEALTHCHECK`, because it holds no program that could send the request. Let your monitoring call the endpoint, best through the proxy.

The log goes to standard error: `docker logs mail-poller`. It has the cause of every `internal_error`, and never a secret or anything from a Message.
