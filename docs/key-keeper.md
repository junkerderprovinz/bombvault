# Key keeper

A second server in your group can keep a sealed copy of your recovery kit. It cannot open it. You open it with one of your five recovery codes.

## Make a deposit {#key-keeper}

You need a [group](pairing.md), a login password and an unused [recovery code](encryption.md#one-password).

1. On the [**Instances**](roles.md) page, switch on **Key keeper** on the other server's card.
2. If you have no recovery codes yet, click **Create codes** in the window that opens and save all five.
3. Click **Make deposit**.

The deposit updates itself when your kit changes. Each code works once. When you have used one, the others still open the copy. **Instances > Key deposit** on your own server shows how many codes are left and makes new ones. The five new codes replace the old ones, and your key keepers get a fresh copy.

!!! warning "Keep two things safe"
    You need the twelve words of the group and a recovery code. Without a code, nobody can open the copy.

!!! note "Deposits from an older version"
    These open with the single code you wrote down back then. Once both servers run a current BombVault and you have recovery codes, your server replaces the copy. Until then, **Instances > Key deposit** tells you that you still need the old code.

## Use it when the server is lost {#use}

1. On the new server, start the [Emergency wizard](emergency.md) and choose **Ask my group**. Enter the twelve words.
2. Pick the deposit and ask for it.
3. On the keeper, open **Instances > Key deposit** and click **Allow** within a day.
4. On the new server, type one of the recovery codes. You have 30 minutes for this after the click on **Allow**.
