# Install on MikroTik with RouterOS and WinBox 4

[Back to the README](../README.en.md) · [Русский](routeros.ru.md) · [Build the image](build.en.md) · [Docker Compose](deploy.en.md)

Send a `.torrent` file or magnet link to the bot in a private Telegram chat. The bot submits the job to Transmission, which downloads the files to your SSD. The bot talks to Telegram over outbound HTTPS and to Transmission over RPC. You can manage downloads without opening incoming ports on the router.

| What you have | Where to start |
|---|---|
| A router and an SSD | Follow steps 1–6. |
| An existing Transmission server | Read steps 1–2. Set up only the network, directories and mount for the bot, then [skip to step 4](#bot-setup). |
| An earlier build of this bot | Go to [upgrades and rollback](#upgrade). |

> **Before you start.** This image targets Linux ARM64. The example uses RouterOS 7.25.3, WinBox 4, Transmission 4.1.5, disk `usb1` and subnet `172.20.0.0/24`. Substitute your disk name and an unused subnet throughout, including the gateway, RPC endpoint and access lists.

> **Shared servers.** Everyone listed in `TT_MASTERS` can control the entire Transmission session. The bot applies a seed ratio target of zero to downloads it adds or resumes. It can also stop other completed seeds with the same per-torrent setting. Use a separate Transmission instance if you need to keep seeding.

## 1. Check the router and download the image

1. Back up your router configuration to a secure location. In **System → Resources**, check that `Architecture Name = arm64`. Under **System → Packages**, look for the enabled `container` package matching your RouterOS version and architecture. If missing, follow [MikroTik's instructions](https://manual.mikrotik.com/docs/containers/) to install it.
2. Open **New Terminal** and check device mode.

   ```routeros
   /system/device-mode/print
   ```

   Only if you see `container: no`, schedule a network outage and run the following command while you have physical access to the router.

   ```routeros
   /system/device-mode/update container=yes
   ```

   Confirm the change as instructed by RouterOS within the time window shown. The device will reboot. A normal software reboot cannot confirm a [device mode change](https://manual.mikrotik.com/docs/system-information-and-utilities/device-mode/).
3. Under **Disks**, check that the external SSD is mounted, writable and has enough free space. This example uses ext4. Formatting erases data. Check the router clock and DNS resolution for HTTPS connections.
4. Download **tg-ru4-ros.tar** and **SHA256SUMS** from the [release](https://github.com/grishgun/tg-torrent-ru/releases/tag/v2.3.0-ru4). From the download directory in PowerShell, calculate the SHA-256 digest and compare it with the entry for this TAR in `SHA256SUMS`. Stop if they differ.

   ```powershell
   Get-FileHash -Algorithm SHA256 -LiteralPath .\tg-ru4-ros.tar
   ```

5. Drag the intact TAR to the root of **Files**. If internal storage is limited, put it on the SSD and use `usb1/tg-ru4-ros.tar` in the **File** field and in the upgrade command.

## 2. Prepare networking and storage

Create `br-containers` under **Bridge → Bridge** and assign `172.20.0.1/24` to it under **IP → Addresses**. Create these interfaces under **Interfaces → VETH**, then add each to `br-containers` under **Bridge → Ports**. The `I` flag is normal before a container starts.

| Service | Name | Address | Gateway |
|---|---|---|---|
| Transmission | `veth-tr` | `172.20.0.2/24` | `172.20.0.1` |
| Bot | `veth-tg` | `172.20.0.3/24` | `172.20.0.1` |

Check **IP → Firewall** before starting the containers. A separate bridge still allows routing between subnets. The following example assumes a dedicated bridge with just these two containers and a standard IPv4 setup. Confirm that the `WAN` list contains only uplinks. Keep `br-containers` out of the `LAN` list.

| Tab | Chain | Match in WinBox | Action |
|---|---|---|---|
| Filter Rules | `input` | In. Interface = `br-containers` | `drop` |
| Filter Rules | `forward` | In. Interface = `br-containers`, Out. Interface List = `!WAN` | `drop` |
| Filter Rules | `forward` | Out. Interface = `br-containers`, Connection State = `new` | `drop` |
| NAT | `srcnat` | Src. Address = `172.20.0.0/24`, Out. Interface List = `WAN` | `masquerade` |

- Place the filters below the `established,related` accepts and above broad allow rules. The `!` in `!WAN` inverts the list match. Skip the NAT rule if you have a general WAN masquerade rule. On a default-deny firewall, allow the required outbound traffic from the containers to the WAN above the final drop.
- Specify a reachable DNS resolver outside the router for both containers. The `input` rule blocks DNS on the router itself. Keep TCP 9091 out of port forwarding rules. If bridged traffic passes through the IP firewall, allow TCP from `172.20.0.3` to `172.20.0.2:9091` before the drops. Review IPv6 filters separately if you use IPv6.
- **For an existing Transmission server**, use its actual endpoint and allow the specific connection from the bot to RPC above the drop rules. Use a protected network or HTTPS with a trusted certificate for a remote server. Plain HTTP in this example is confined to the isolated bridge.

Create the directories on the SSD under **Files**. In **Container → Mounts → New**, add one entry per row. Entries with the same **List** name form a group.

| List | Src on SSD | Dst in container | Mode |
|---|---|---|---|
| `TR-MOUNTS` | `/usb1/configs/transmission` | `/config` | `rw` |
| `TR-MOUNTS` | `/usb1/torrents` | `/downloads` | `rw` |
| `TG-MOUNTS` | `/usb1/configs/tg-torrent` | `/config` | `rw` |

Create `complete` and `incomplete` inside `usb1/torrents`. UID/GID `1000:1000` must be able to write to the directories. The bot only needs its own configuration mount. It can still delete downloads through RPC, so grant Telegram access carefully.

Also create the parent directory `usb1/containers` and the directories `usb1/tmp` and `usb1/layers`. For a new installation, open **Container → Config** and set **Tmpdir** to `/usb1/tmp` and **Layer Dir** to `/usb1/layers`. These settings are global. Preserve working paths if your router already hosts other containers.

## 3. Start Transmission

Under **Container → Envs → New**, add a separate entry for each key with **List** set to `TR-ENV`. Replace values in angle brackets. Omit the brackets and quotes in WinBox.

| Key | Value |
|---|---|
| `PUID` | `1000` |
| `PGID` | `1000` |
| `TZ` | `Etc/UTC` or your time zone |
| `USER` | `trbot` |
| `PASS` | `<unique RPC password>` |
| `WHITELIST` | `127.0.0.1,172.20.0.3` |

For the Transmission image pull, set **Registry URL** to `https://ghcr.io` in **Container → Config**. This changes the registry for the router. Account for other images and registry credentials before switching. Importing the bot TAR does not require changing registries.

Open **Container → Container → New** and fill in these fields.

| Field | Value |
|---|---|
| Name | `transmission` |
| Remote Image | `linuxserver/transmission:arm64v8-4.1.5-r0-ls376` |
| Check Certificate | On |
| Root Dir | `/usb1/containers/transmission` |
| Interface | `veth-tr` |
| Mountlists / Envlists | `TR-MOUNTS` / `TR-ENV` |
| Logging | On during setup |
| Privileged / Start On Boot | Both off |

Keep the defaults for **User**, **Entrypoint** and **Cmd**. Save and wait for extraction to finish and the `S` flag to appear. Click **Start**. Once you see `R`, run the checks below separately in **New Terminal**.

```routeros
/container/shell transmission user=abc cmd="id; test -w /downloads/complete && test -w /downloads/incomplete && echo WRITE_OK || echo CHECK_FOLDERS"
```

```routeros
/container/shell transmission cmd="curl -sS --max-time 5 -D - -o /dev/null http://127.0.0.1:9091/transmission/rpc | head -n 1"
```

Expect `WRITE_OK` and `401 Unauthorized`. The request deliberately omits credentials. A 401 confirms that the local service responds and requires authentication. Step 6 checks access from the bot.

Check that `usb1/configs/transmission/settings.json` points completed downloads to `/downloads/complete`. To separate unfinished downloads, set their directory to `/downloads/incomplete` and enable it. The settings are `download-dir`, `incomplete-dir` and `incomplete-dir-enabled`, with underscores in the newer format. If a change is needed, stop Transmission, back up the file, edit the existing keys and start Transmission again. Set the username and password through `TR-ENV` as described in the [LinuxServer guide](https://docs.linuxserver.io/images/docker-transmission/).

<a id="bot-setup"></a>
## 4. Create a Telegram bot and configure TG-ENV

Open [@BotFather](https://t.me/BotFather) in Telegram, send `/newbot` and save the token. Use a dedicated bot because the application removes the webhook on startup and switches to polling for messages. Keep the token, passwords, `state.json`, full router exports and **Env Current** screenshots private.

In **Container → Envs**, add entries with **List** set to `TG-ENV`.

| Key | Value |
|---|---|
| `TT_BOT_TOKEN` | `<token from BotFather>` |
| `TT_MASTERS` | `<numeric Telegram user ID>` or temporarily `1` |
| `TR_URL` | `http://172.20.0.2:9091/transmission/rpc` |
| `TR_AUTH` | `trbot:<same RPC password>` |
| `TZ` | `Etc/UTC` or your time zone |

For an existing server, substitute its address and credentials. Permit RPC from the bot's IP as seen by the server. Inside the bot container, `127.0.0.1` refers to the bot itself. If RPC is unauthenticated on a trusted network, omit `TR_AUTH`. To authorize several users, separate their numeric IDs with commas.

**Optional proxy.** If direct access to Telegram is unavailable, add `HTTPS_PROXY` = `https://<user>:<password>@<host>:<port>` and `NO_PROXY` = `localhost,127.0.0.1,172.20.0.2` to `TG-ENV` only. Use your proxy's scheme, URL-encode special characters in the credentials and include your actual RPC host in `NO_PROXY`. The bot proxy leaves Transmission's download traffic unchanged.

## 5. Import the bot image

Open **Container → Container → New**.

| Field | Value |
|---|---|
| Name | `tg-torrent-ru` |
| File | `tg-ru4-ros.tar` |
| Remote Image | Leave blank |
| Root Dir | `/usb1/containers/tg-torrent-ru` |
| Interface | `veth-tg` |
| Mountlists / Envlists | `TG-MOUNTS` / `TG-ENV` |
| User / Entrypoint / Cmd | Keep defaults |
| Logging | On during setup |
| Privileged / Start On Boot | Both off |

Click **OK**. Wait for `S` and the tag `local/tg-torrent-ru:2.3.0-ru4-ros`. Before clicking **Start**, stop all other instances using this Telegram token and disable their autostart. Each container needs its own **Root Dir**.

If you set `TT_MASTERS=1` alone, send `/start` in a private chat. The bot will reply with your numeric user ID. Stop it, replace `1` with that ID under **Envs → TG-ENV → TT_MASTERS**, and click **Start** again.

## 6. Verify the installation

1. In **Container → Log**, look for `Keeping state` with the path `/config/state.json`. Check **Files** for the file under `usb1/configs/tg-torrent`.
2. Send `/menu`. Open **📊 Статистика** (Statistics), then **⚙️ Ещё → 💾 Место на SSD** (More → SSD space). Look for Transmission data and the path `/downloads/complete`. The menu alone does not test RPC.
3. Send a small torrent you have permission to share, such as a Linux image. Check for the file in `usb1/torrents/complete`, a completion notification and stopped seeding. The bot sets a target seed ratio of zero. Uploads can still occur during the download. Check your tracker's rules.
4. Enable **Start On Boot** for both containers after testing. Changing this setting can restart the containers. After the next reboot, check for `R` and open Statistics again. This command displays status without printing credentials.

```routeros
/container/print without-paging proplist=name,tag,interface,mountlists,envlists,start-on-boot,memory-current
```

If you use SMB to retrieve files, share only the completed downloads directory on your home network. After moving a file to your PC, open the torrent card and choose **Из списка → Убрать из списка** (Remove from list). **Удалить с SSD** (Delete from SSD) deletes data on the server.

<a id="upgrade"></a>
## Upgrades and rollback

1. Keep the previous working TAR for rollback. Check the new image's checksum and upload it to **Files**. If you are switching from a registry-based bot with a different name, use a separate **Root Dir** and a new container as in step 5.
2. Stop only the bot and wait for `S`. Back up `usb1/configs/tg-torrent/state.json` to a secure location. Check the container name. For an existing `tg-torrent-ru` installed from a TAR, run these commands individually and stop on error.

   ```routeros
   /container/set [find where name="tg-torrent-ru"] file=tg-ru4-ros.tar
   /container/repull [find where name="tg-torrent-ru"]
   ```

3. Wait for import to finish, the new tag to appear and the flag to show `S`. Check **Mountlists**, **Envlists** and **Interface**. Click **Start**, send `/menu` and check Statistics.
4. To roll back, stop the bot and repeat with the previous TAR filename. Restore the state backup before starting if needed. Transmission retains the download cap across bot rollbacks. Leave shared layers and `_work` directories intact.

## Troubleshooting

| Symptom | What to check |
|---|---|
| `F` or `layer missing` | Check ARM64, the TAR path and SHA-256, free space and the SSD mount. Import the verified archive again. |
| No Telegram response | Check the token, `TT_MASTERS`, clock, DNS, access to `api.telegram.org:443` and the proxy. A 409 usually means a second instance is polling with the same token or a webhook is active. |
| The menu works but Statistics fails | Check `TR_URL`, `NO_PROXY`, network access and port 9091. If RPC returns 401 **to the bot**, check `TR_AUTH`. For 403 check `WHITELIST`, and for 421 check the accepted RPC hostnames. |
| `Cannot save the state file` | Check that `TG-MOUNTS` is mounted `rw`. The bot needs write access to the directory to create and replace the file. The minimal bot image has no shell. |
| RPC stalls during downloads | Check CPU load, disk errors and memory limits. A low **Memory High** may throttle Transmission as file cache grows. Check available RAM before changing limits. For comparison, try a lower speed via **Ещё → Ограничение скорости** (More → Speed limit). |

If you need to change ownership of the state directory, stop every service and container using the SSD, safely eject it and attach it to a Linux host. Confirm you have the right drive and that the directory is not a symbolic link. Replace the example mount point `/mnt/ssd` with yours. Run the second command only if the file exists.

```bash
sudo chown 1000:1000 /mnt/ssd/configs/tg-torrent
sudo chown 1000:1000 /mnt/ssd/configs/tg-torrent/state.json
```

Safely eject the SSD, reconnect it to the router, check its mount path and start the containers. Further references include [RouterOS container settings](https://manual.mikrotik.com/docs/cli-reference/container/) and [Transmission settings](https://github.com/transmission/transmission/blob/main/docs/Editing-Configuration-Files.md).
