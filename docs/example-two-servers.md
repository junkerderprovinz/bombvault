# Example: two servers keep each other's copies

**TOWER** runs the containers. **VAULT** is a second Unraid box that takes the copies and refuses to delete them.

## Step by step {#worked-example-two-unraid-boxes-end-to-end}

1. **Prepare both.** Set a login password under **Settings > Security**. Switch on **Instances** under **Settings > Instances**, and the page is in the menu.
2. **Pair them.** On TOWER, open **Settings > Pairing** and click **Generate phrase**. If there is one already, use **Show phrase**. On VAULT, click **Enter phrase** and enter the twelve words. Then click **Approve** on both, under **Waiting for approval**.
3. **Ask.** On TOWER, open **Instances** and switch on **Receiver** on VAULT's card. Pick what should be copied, such as containers, and **VAULT's receiving server** as the place. Click **Send request**.
4. **Allow.** On VAULT, open **Instances** and click **Allow** on TOWER's card. The first time, VAULT asks for a folder, such as `user/appdata/rest-server`. Click **Set up and continue**, and the receiving server starts.
5. **Check.** On TOWER, the new location is under **Storage locations** with delete protection on. After the next backup, the copy is there.

To check the protection, click **Test delete protection now** on the location's page. If it says **Not protected**, the container `rest-server` on VAULT lacks the option `--append-only`. If the test is inconclusive, the address or the login is usually wrong.

## Watch the copies on VAULT {#watch}

On VAULT, switch on **Receiver** under **Settings > Instances**. It is a different switch from the one in step 3. Then open TOWER's **Details** under **Instances** in the menu, click **Add received repo** and pick the received repository.

## The other direction {#mutual}

Repeat steps 3 to 5 from VAULT. Each box then keeps the other's copies, and neither can delete them.

!!! tip "Folders are entered without `/mnt`"
    Type `user/appdata/rest-server`, not `/mnt/user/appdata/rest-server`. If you paste a full path, BombVault tells you the right one.
