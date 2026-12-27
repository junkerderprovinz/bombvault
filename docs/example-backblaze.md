# Example: copy to Backblaze B2

Containers and the self-backup should also live at Backblaze B2. The steps fit Wasabi, Hetzner Object Storage and most other S3 services too.

## At Backblaze {#b2}

1. Create a private bucket, for example `tower-backups`.
2. Set its lifecycle to keep only the last version. Otherwise B2 keeps deleted data and bills you for it.
3. Under **Application Keys**, create a key with read and write access to this bucket. Note the key ID and the application key, because B2 shows it only once.

## In BombVault {#example-s3}

1. Open **Settings > Storage locations**, click **S3 service** and pick **Backblaze B2**.
2. Enter the key ID as **Access key ID** and the application key as **Secret access key**.
3. Enter the bucket's address as **Endpoint**, such as `s3.eu-central-003.backblazeb2.com`, and `tower-backups` as **Bucket**.
4. Click **Test connection**. It should say **Connection established**.
5. Create a **New folder** called `bombvault`.
6. Leave **Delete protection (append-only)** off, so BombVault can remove old backups.
7. Tick **Containers** and **Self-backup**, then click **Save storage location**.

## The first copy {#first-copy}

It starts after the next backup, or at once with **Replicate now** in the **Off-site copies** card. 200 GB take about four and a half hours at 100 Mbit/s. Later copies send only what is new. To keep your line free, set **Upload limit** on the location's page, for example `5120` KB/s for 5 MB/s.

It worked when **Off-site** says **copy up to date** under **Protection status**.

Then [download the recovery kit](recovery-kit.md) again, so it knows the new location.

## Cloudflare R2 {#r2}

Create an object token there and paste the S3 address from the R2 dashboard. BombVault takes the server and the bucket from it.
