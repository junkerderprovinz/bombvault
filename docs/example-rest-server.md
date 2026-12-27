# Example: a rest-server you run yourself

A rest-server in append-only mode refuses deletes, so its copy survives an attack on your server. You need a second box with Docker, for example at a friend's place. If BombVault runs there too, a [receiving server](receiver.md#receiving-server) is less work.

## On the second box {#example-rest-server}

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
2. Enter the address with the user at the end, such as `http://192.168.2.20:8000/bombvault`, then the **User name** and **Password**.
3. Click **Test connection**.
4. Switch on **Delete protection (append-only)**.
5. Tick the sections and click **Save storage location**.
6. After the first copy, open the location's page and click **Test delete protection now**. It should say **Last: delete refused**. If not, `--append-only` is missing.
7. In **Off-site copies**, click **Edit** in the section's row and set a **Growth budget**. BombVault cannot clean up this copy, so you want a warning before the disk is full.

Over the internet, put the server behind HTTPS or a VPN. For a certificate of your own, see [Notes per service](storage-locations.md#service-notes).
