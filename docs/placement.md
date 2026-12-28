# Choose where an entry goes

By default every entry uses the storage locations of its section. A section is all entries of one kind, such as **Containers** or **VMs**.

## Per section {#placement-defaults}

Open **Settings > Storage locations**. The **Storage locations per section** card draws each section with lines to its storage locations. Click a line to switch it on or off. **Switches** shows the same as buttons.

The change counts for the next backup. Backups already made stay where they are and can still be restored.

- **Local off:** the section backs up straight to the off-site location, including the entries that already have backups. BombVault asks first.
- **Everything off:** the section says **Not backed up**.

## Per entry {#placement}

1. Open the entry under **Backups**, then its **Settings** tab.
2. In the **Schedule and storage location** card, click the places on or off. The ones that are on light up and get its backups. One has to stay on.

An entry with a choice of its own no longer follows its section. **Follow the default** brings it back and says beforehand what changes.

A place that no longer gets the entry shows as **Earlier backups only**. You can restore from it.

The **Schedule and storage location** card also counts the sites that hold the entry and says whether 3-2-1 is met: three copies, two media, one off-site. BombVault cannot check the two media.

## Direct repositories {#direct-repositories}

With **Local** switched off, an entry is written straight to the off-site location, into a folder beside the normal one that ends in `-direct`. BombVault creates it and gives it the location's sign-in, limits and keep rule. The entry is copied from there to its other locations.

If you limited the access key to one folder at the cloud provider, BombVault cannot reach the `-direct` folder beside it. Give the key access to the folder above there.

## Off the premises {#off-the-premises}

Remote locations count as outside the house. Is your rest-server in the same building? Switch **Off the premises** off in its **Connection** card. This changes only the 3-2-1 count.
