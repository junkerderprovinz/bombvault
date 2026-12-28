# Example: a rest-server you run yourself

A rest-server in append-only mode refuses deletes, so its copy survives an attack on your server. You need a second box with Docker, for example at a friend's place. If BombVault runs there too, a [receiving server](receiver.md#receiving-server) is less work.

## On the second box {#example-rest-server}

Open the terminal there. Replace `/mnt/user/backups/rest-server` with a folder on that box and run this:

```sh
docker run -d --name rest-server --restart unless-stopped \
  -p 8000:8000 \
  -v /mnt/user/backups/rest-server:/data \
  -e OPTIONS="--append-only --private-repos" \
  restic/rest-server
docker exec -it rest-server create_user bombvault
```

The last line asks for a password for the user `bombvault`.

## In BombVault {#in-bombvault}

1. Open **Settings > Storage locations**, click **NAS or server** and pick **rest-server**.
2. Enter the second box's IP with port 8000 and the user at the end, such as `http://192.168.2.20:8000/bombvault`, then the **User name** and **Password**.
3. Click **Test connection**.
4. Switch on **Delete protection (append-only)**.
5. Tick what should be copied there, such as containers or VMs, and click **Save storage location**.
6. After the first copy, open the location's page and click **Test delete protection now**. It should say **Last: delete refused**. If not, `--append-only` is missing.
7. BombVault cannot clean up this copy, so get a warning before the disk is full. Under **Settings > Storage locations**, in the **Off-site copies** card, click **Edit** at the section, then **Edit** again at the rest-server. In **Growth budget**, enter the size in GB from which you want the warning, and save.

If the box is at a friend's place, connect both over a VPN such as Tailscale or WireGuard and use the VPN address in step 2. HTTPS works too. For a certificate of your own, see [Notes per service](storage-locations.md#service-notes).
