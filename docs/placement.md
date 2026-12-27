# Choose where an entry goes

By default every entry goes where its section goes.

## Per section {#placement-defaults}

The **Storage locations per section** card draws each section with lines to its storage locations. Click a line to switch it on or off. **Switches** shows the same as buttons.

The change counts for the next backup. Backups already made stay where they are and can still be restored.

- **Local off:** the section backs up straight to the off-site location. BombVault asks first.
- **Everything off:** the section says **Not backed up**.

## Per entry {#placement}

1. Open the entry under **Backups**, then its **Settings** tab.
2. In **Schedule and storage location**, light the places that should get its backups. One has to stay lit.

An entry with a choice of its own no longer follows its section. **Follow the default** brings it back and says beforehand what changes.

A place that no longer gets the entry shows as **Earlier backups only**. You can restore from it.

The card also counts the sites that hold the entry and says whether 3-2-1 is met: three copies, two media, one off-site. BombVault cannot check the two media.

## Direct repositories {#direct-repositories}

With **Local** dark, an entry is written straight to the off-site location, into a folder beside the normal one that ends in `-direct`. BombVault creates it and gives it the location's sign-in, limits and keep rule. The entry is copied from there to its other locations.

If your key is limited to one folder, it cannot reach the `-direct` folder beside it. Limit the key to the folder above.

## Off the premises {#off-the-premises}

Remote locations count as outside the house. Is your rest-server in the same building? Switch **Off the premises** off in its **Connection** card. This changes only the 3-2-1 count.
