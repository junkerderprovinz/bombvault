# Where a node's backups go

A [node](nodes.md) is another BombVault whose backups your server at home plans. That server is called home here. You pick the place for the backups when you add the node. **Edit placement** on its card changes it later. Old backups stay at the old place.

| Place | Good for | Can the node delete backups? |
|---|---|---|
| **This instance's receiving server** | Most cases | No |
| **A storage location** | Home has no room or is hard to reach | Usually yes |
| **Keep them on the node** | The node is reachable from the internet, home is not | No |

## This instance's receiving server {#to-receiver}

If there is none yet, click **Set up receiving server** and pick a folder and a port. Then fill in **Address for nodes**:

- `https://…` if the receiving server is reachable from the internet. For that, a reverse proxy or a tunnel passes requests from the internet on to it, such as Nginx Proxy Manager or Cloudflare Tunnel. If you have a certificate of your own, paste it under **Certificate**.
- `http://` only with a private IP address and the port. That is one from your home network such as `http://192.168.1.50:8000`, or from a VPN such as WireGuard `10.0.0.5` or Tailscale `100.101.102.103`.

BombVault refuses plain `http://` to a public address.

For a laptop that should back up only at home, the home network address is enough. Away from home, its backups wait until it is back or connected over a VPN.

## A storage location {#to-location}

This works with S3 and rest-servers the node can reach itself. The node needs a [saved sign-in](storage-locations.md#sign-ins) of its own, different from home's. With it, the node can usually delete what is there.

## Keep them on the node {#keep-on-node}

![The plan step with Keep them on the node picked, the address https://203.0.113.7:8443 and the note about the open port.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![The plan step with Keep them on the node picked, the address https://203.0.113.7:8443 and the note about the open port.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. Under **Address of the node**, enter its public address and a free port, such as `https://203.0.113.7:8443`.
2. Open that port in the node's firewall.

The node starts the container `bombvault-node-rest-server`. Home fetches a copy after each backup, and looks once an hour for one it missed. If the node is a computer, this place is not offered.

## Also copy off-site {#copy-onward}

Switch on **Copy off site with this instance's backups**. Home then sends the node's backups to its own off-site locations, on the same plan. The node needs no sign-in for that. Copies keep the node's keep rule, not the location's. Home copies no node backups into a [shared repository](shared-repository.md).
