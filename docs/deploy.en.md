[English overview](../README.en.md) · [Русский](deploy.ru.md) · [MikroTik / RouterOS](routeros.en.md)

# Run the bot with Docker Compose

This guide connects one bot to an **existing Transmission server**. The bot uses Telegram long polling and Transmission RPC. Transmission owns the downloads. The bot needs no incoming ports, no mount of the download directory and no access to the Docker socket. Its menus are in Russian.

> **Before connecting a shared server**
> Anyone listed in `TT_MASTERS` can control the entire Transmission session, including deleting data. The bot sets a per-torrent seed ratio target of zero on downloads it adds or resumes. Its watcher can also stop other completed seeds with a custom zero ratio. Use a separate instance if you must continue seeding.

## 1. Prepare the host and bot

Use Docker Engine with a current Compose plugin on Linux. Run the commands in the extracted project directory, beside [compose.yaml](../compose.yaml). Confirm `docker compose version` works.

1. Open [@BotFather](https://t.me/BotFather), send `/newbot`, choose a name and a username, and save the token privately.
2. Use a dedicated token. At startup the bot clears the Telegram webhook. Stop any previous instance using this token before starting the new one.
3. Enable password authentication on Transmission RPC. Restrict access to your private network and permit the bot's address or subnet. Keep port 9091 off the public internet.
4. Create your private settings file once.

```sh
test -e .env || install -m 600 .env.example .env
```

Open `.env` in your editor. Keep the quotes around tokens and passwords, especially if a value contains `$` or `#`. Set the following values.

| Setting | What to enter |
|---|---|
| `TT_BOT_TOKEN` | Token issued by BotFather |
| `TT_MASTERS` | Your numeric Telegram **user** ID, or temporarily `1` to discover it |
| `TR_URL` | Full RPC URL as seen from the container, including `/transmission/rpc` |
| `TR_AUTH` | Transmission RPC credentials in the form `username:password`. The first colon separates them. |
| `BOT_TZ` | Time zone for scheduled reports, for example `Europe/Berlin`. The default is UTC. |

Keep `.env` out of Git and screenshots. Docker administrators can read container environment variables. A value exported in your shell may override `.env`. Use `docker compose config --quiet` for validation because plain `config` prints resolved values.

## 2. Choose the RPC connection

**Transmission on a NAS or another host.** Use a reachable address such as `https://nas.example.org/transmission/rpc` with a trusted certificate. A direct URL such as `http://192.0.2.10:9091/transmission/rpc` needs your actual LAN IP in place of the example. HTTP exposes credentials to anyone able to observe that traffic. Use it only on an isolated, trusted network. Inside the bot container, `localhost` points to the bot itself.

**Transmission in another Compose project.** Find its network with `docker network ls`. Choose a trusted network that also allows outbound HTTPS to Telegram. If its name is `media_default`, create a local `compose.override.yaml` beside `compose.yaml` with these contents.

```yaml
services:
  bot:
    networks: [rpc]
networks:
  rpc:
    external: true
    name: media_default
```

Set `TR_URL='http://transmission:9091/transmission/rpc'` if the server's service name is `transmission`. Substitute its service name and internal port if different. Allow the chosen hostname in Transmission's RPC host whitelist when enabled. No host port publishing is needed.

**Optional Telegram proxy.** Set `BOT_HTTPS_PROXY='https://proxy.example.org:8443'` and replace the example endpoint. Include the exact RPC hostname or IP in `BOT_NO_PROXY`, for example `'localhost,127.0.0.1,transmission,nas.example.org'`. Compose passes these as `HTTPS_PROXY` and `NO_PROXY` to the bot. Leave the proxy URL empty for direct access. This setting does not route Transmission's peer traffic.

## 3. Build and connect

```sh
docker compose config --quiet
docker compose build bot
docker compose run --rm --no-deps bot -version
docker compose up -d bot
docker compose logs --tail=40 bot
```

The version should include `2.3.0-ru4`. Look for `Keeping state` and `Telegram bot authorized`. The bot can start before RPC is reachable, so verify a live request below.

**If you used `TT_MASTERS=1`**, open a private chat with your bot and send `/start`. Copy the user ID from the reply. Replace `1` with that ID in `.env` and run the following command. The placeholder only returns the sender's ID. Additional trusted IDs can be separated by commas. Avoid usernames, which can change owners.

```sh
docker compose up -d --force-recreate bot
```

In a private chat, send `/whoami` to check your account and `/menu` to open the panel. Tap **📊 Статистика** (Statistics) and compare the results with Transmission. Send `/notify` to inspect notifications. Try a small torrent you may distribute, then check completion and the stopped state in Transmission.

## 4. State, updates and troubleshooting

The image runs as UID/GID `1000:1000`. The named volume `bot-state` stores `/config/state.json`. If you replace it with a bind mount, mount the **directory** at `/config` and make it writable by that UID. The bot saves via a temporary file and rename. Test write access with `docker compose exec bot sh -c 'test -w /config && echo OK'`.

For an update, stop the bot, back up its state outside the repository, replace the project files with the new release, and rebuild. Keep your local `.env` and any network override. Choose a new backup name each time.

```sh
docker compose stop bot
docker compose cp bot:/config/state.json ../tg-state-backup.json
```

After installing the new files, run `docker compose up -d --build bot`. Check the logs and `/menu`. Keep backups private. Avoid `docker compose down -v`, which removes the state volume. After changing only `.env`, recreate the container as in step 3.

| Symptom | Check |
|---|---|
| No Telegram response | Check credentials, DNS and HTTPS access to `api.telegram.org`. A polling conflict usually means a second process is using the same token. |
| Bot answers only with an ID | Replace `TT_MASTERS=1`, check shell overrides and recreate the container. |
| RPC timeout or access denied | Check the URL from the bot network, firewall, `BOT_NO_PROXY`, RPC authentication (401), client whitelist (403) and accepted hostnames (421). |
| Settings lost on restart | Look for `Cannot save the state file`. Verify volume ownership and keep the same Compose project name. |

For background, see [Compose networking](https://docs.docker.com/compose/how-tos/networking/) and [Telegram bot setup](https://core.telegram.org/bots/features#botfather).
