# Example: a VPS as a node

Home is the Unraid box `tower` with a [receiving server](receiver.md#receiving-server) behind `https://backup.tower.example.org`. The VPS `vps-helsinki` runs Nextcloud and Caddy with data in `/srv/appdata`.

## On the VPS {#example-vps}

1. Save this as `docker-compose.yml`. The port listens only on the VPS itself, so BombVault stays off the internet.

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

2. Run `docker compose up -d`.
3. On your computer, run `ssh -L 3443:localhost:3443 vps-helsinki` and open `https://localhost:3443`.

## Connect it {#connect}

1. On `tower`, open **Instances > Add > Server with BombVault** and click **Show phrase**.
2. On the VPS, open **Settings > Pairing > Enter phrase** and enter the words.
3. On `tower`, click **Next** when it says **vps-helsinki has joined this server.**
4. Pick **This instance's receiving server** and enter `https://backup.tower.example.org` under **Address for nodes**.
5. Keep the suggested time and click **Done**.

The next morning, the card of `vps-helsinki` shows its last backup, and **Backups** lists its containers.

## Copy it to B2 as well {#example-copy-onward}

`tower` copies its containers to B2 every night. With **Copy off site with this instance's backups** on, the VPS's containers go along. If home keeps 7 backups of each container and B2 keeps 14, B2 holds 14 of `tower`'s and 7 of the VPS's.
