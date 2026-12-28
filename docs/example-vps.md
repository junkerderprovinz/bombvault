# Example: a VPS as a node

The Unraid server `tower` at home plans the backups of a rented server on the internet (VPS). The VPS is then called a [node](nodes.md), and `tower` is called home.

`tower` has a [receiving server](receiver.md#receiving-server) at `https://backup.tower.example.org`. The VPS `vps-helsinki` runs Nextcloud and Caddy with data in `/srv/appdata`.

## On the VPS {#example-vps}

1. In a terminal, sign in to the VPS with `ssh vps-helsinki`. Run `mkdir bombvault && cd bombvault && nano docker-compose.yml`, paste this and save with Ctrl+O, Enter and Ctrl+X. The port is open only on the VPS itself, not on the internet.

    ```yaml
    services:
      bombvault:
        image: junkerderprovinz/bombvault:latest
        restart: unless-stopped
        hostname: vps-helsinki
        container_name: bombvault
        volumes:
          - ./config:/config
          - /var/run/docker.sock:/var/run/docker.sock
          - /srv/appdata:/host/user
        environment:
          PLATFORM: generic
          HOST_SOURCE_ROOT: /srv/appdata
        ports:
          - "127.0.0.1:3443:3443"
    ```

2. Run `docker compose up -d` in that folder.
3. On your computer, run `ssh -L 3443:localhost:3443 vps-helsinki` in a second terminal and leave it open. `https://localhost:3443` then opens the BombVault of the VPS.

## Connect it {#connect}

1. On `tower`, set a login password under **Settings > Security** if it has none. Then open **Settings > Instances > Open**, pick **Add > Server with BombVault** and click **Show phrase**. The first time, the button is called **Generate phrase**.
2. On the VPS, open **Settings > Pairing > Enter phrase** and enter the words.
3. When `tower` says **vps-helsinki has joined this server.**, click **Next** there.
4. Pick **This instance's receiving server** and enter `https://backup.tower.example.org` under **Address for nodes**.
5. Keep the suggested time under **Backs up daily at** and click **Done**.

The next morning, the card of `vps-helsinki` shows its last backup, and **Backups** lists its containers.

## Copy it to B2 as well {#example-copy-onward}

`tower` copies its containers to B2 every night. To send the VPS's along, click **Edit placement** on its card and switch on **Copy off site with this instance's backups**. If home keeps 7 backups of each container and B2 keeps 14, B2 holds 14 of `tower`'s and 7 of the VPS's.
