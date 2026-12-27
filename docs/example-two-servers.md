# Example: two servers keep each other's copies

**TOWER** runs the containers. **VAULT** is a second Unraid box that takes the copies and refuses to delete them.

## Step by step {#worked-example-two-unraid-boxes-end-to-end}

1. **Set a login password** on both.
2. **Pair them.** On TOWER, open **Settings > Pairing** and click **Generate phrase**. On VAULT, click **Enter phrase** and enter the twelve words. Approve each other.
3. **Ask.** On TOWER, open **Instances** and switch on **Receiver** on VAULT's card. Pick the sections and **VAULT's receiving server**.
4. **Allow.** On VAULT, open **Instances** and click **Allow** on TOWER's card. The first time, VAULT asks for a folder, such as `user/appdata/rest-server`, and starts the server.
5. **Check.** On TOWER, the new location is under **Storage locations** with delete protection on. After the next backup, the copy is there.

If the test says **not protected**, `--append-only` is missing on the rest-server. **Inconclusive** usually means a wrong address or login.

## Watch the copies on VAULT {#watch}

On VAULT, switch on **Receiver** under **Settings > Instances**. Open TOWER's **Details** and add the received repository from the list.

## The other direction {#mutual}

Repeat steps 3 to 5 from VAULT. Each box then keeps the other's copies, and neither can delete them.

!!! tip "Folders are entered without `/mnt`"
    Type `user/appdata/rest-server`, not `/mnt/user/appdata/rest-server`. If you paste a full path, BombVault tells you the right one.
