# Restauration

Chaque restauration commence sur la page **Restauration** : choisissez une section, cherchez ce que vous voulez récupérer et choisissez une sauvegarde. Une seule fenêtre restaure tous les types d'éléments et pose ses questions par étapes. Par défaut, rien ne change sur l'original, car la sauvegarde revient à côté de lui.

![La page Restauration avec les sections sous forme de tuiles, la recherche et la carte Stacks.](assets/screenshots/restore/page-dark.png#only-dark)
![La page Restauration avec les sections sous forme de tuiles, la recherche et la carte Stacks.](assets/screenshots/restore/page-light.png#only-light)

## La page Restauration {#page}

- **Sections** liste les sections sous forme de tuiles, chacune avec le nombre d'éléments qui ont des instantanés.
- **Que voulez-vous restaurer ?** cherche parmi les éléments de la section choisie. Chaque ligne montre son instantané le plus récent, et **Ouvrir l'élément** mène à la page de l'élément.
- **Trouver un fichier** cherche un fichier ou un dossier par son nom dans chaque sauvegarde, voir [Retrouver un fichier](#find-a-file).
- **Stacks** liste les projets Compose avec au moins deux conteneurs sauvegardés, comme `immich` avec sa base de données et Redis. La recherche trouve une stack par son nom ou par n'importe lequel de ses conteneurs.
- **En cours** montre une restauration pendant qu'elle tourne, même après la fermeture de sa fenêtre.
- **Urgence** lance l'assistant d'urgence pour un serveur qui a disparu ou qui a été reconfiguré, voir [Assistant d'urgence](offsite-recovery.md#emergency).
- **Autres sources** contient **Depuis un ancien dossier de sauvegarde**, pour les sauvegardes d'un autre BombVault, **Importer depuis le plugin Appdata.Backup** et **Tâches de Duplicati, Duplicacy ou Borg**.
- **Autres serveurs** liste les autres serveurs d'un dépôt partagé dont ce serveur fait partie, voir [Autres serveurs](#other-servers).

![La page Restauration sur un téléphone.](assets/screenshots/restore/page-phone-dark.png#only-dark)
![La page Restauration sur un téléphone.](assets/screenshots/restore/page-phone-light.png#only-light)

## La fenêtre de restauration {#window}

Un clic sur un élément ouvre **Restauration** avec son nom. Elle pose ses questions par étapes, et chaque étape peut être modifiée avant le départ :

1. **Sauvegarde** : l'instantané recommandé est présélectionné. C'est le plus récent, ou, après une anomalie ouverte, le dernier avant elle. La sauvegarde prise avant une restauration précédente contient l'état que cette restauration a remplacé, elle est donc écartée sauf s'il n'y en a pas d'autre. Les plus anciens figurent dans la liste, et **Comparer** montre ce qui diffère entre deux d'entre eux.
2. **Source** : d'où viennent les fichiers, quand un instantané existe à plusieurs endroits. **Local** est le plus rapide.
3. **Quoi** : **Tous**, ou **Fichiers individuels**, où vous cochez les fichiers et dossiers voulus.
4. **Où** : la cible. Les choix dépendent du type d'élément :

    | Cible | Ce qu'elle fait |
    |---|---|
    | **À côté de l'original** | Le réglage par défaut. Un conteneur revient comme un second conteneur nommé `<name>-restored` avec ses propres ports, les disques et la NVRAM d'une VM atterrissent dans un dossier nommé `<folder>-restored`, et un ensemble de dossiers revient sous `<path>-restored`. Rien ne change sur l'original. |
    | **Remplacer l'original** | Écrase ce qui s'y trouve maintenant. Avec **Sauvegarder d'abord l'état actuel**, activé par défaut, BombVault sauvegarde d'abord l'état d'aujourd'hui pour que vous puissiez revenir en arrière. Si cette sauvegarde échoue, la restauration ne démarre pas. Cela fonctionne aussi pour un conteneur ou une VM qui a disparu du serveur : les dossiers que la restauration écrase sont sauvegardés à part. |
    | **Dans un dossier** | Seulement les fichiers, pour les parcourir. |
    | **Télécharger en ZIP** | La clé flash, pour une nouvelle clé. BombVault n'écrit jamais dans la clé flash en service. |
    | **Dans un nouveau jeu de données** et **Restaurer dans le jeu de données** | Jeux de données ZFS, voir [Jeux de données ZFS](zfs-datasets.md#restore). |

5. **Ce qui se passe** dit en mots ce que fera la restauration, et une scène montre la cible choisie.

Avant que **Restaurer** se déverrouille, la fenêtre vérifie que le dépôt répond, que la clé l'ouvre, que l'instantané est là et que la cible a la place voulue. Tant qu'un contrôle échoue, le bouton reste verrouillé, et le (i) qu'il contient dit lequel.

La fenêtre montre aussi ce que la restauration change par rapport à ce qui est là maintenant : fichiers nouveaux, remplacés et inchangés, avec la liste à la demande, et les fichiers de la cible qui ne sont pas dans la sauvegarde et restent où ils sont. restic établit cela à blanc d'après la taille et la date de modification, sans lire les fichiers, et une très grande arborescence s'arrête après 30 secondes et le dit. Pour les conteneurs et les VMs, elle compare les réglages que la restauration recrée à ceux en service : image et tag, ports, noms de variables et volumes, ou mémoire, vCPUs, disques et réseau.

Certaines choses peuvent arrêter une restauration avant qu'elle change quoi que ce soit. L'IP statique et les ports publiés d'un conteneur doivent être libres, et son réseau doit exister. Un réseau bridge que la sauvegarde a enregistré, comme le réseau d'un projet Compose, fait exception. S'il manque, la restauration le crée tel qu'il était, et le contrôle le signale. Un réseau macvlan ou ipvlan comme `br0` d'Unraid dépend des interfaces du serveur lui-même, configurez-le donc à nouveau dans les paramètres Docker d'Unraid ou les paramètres réseau de TrueNAS. Sur Unraid, toute restauration sur place refuse un dossier qui n'est pas sur un pool ou un partage monté, car les fichiers atterriraient en mémoire et disparaîtraient au redémarrage. Une restauration sur place nomme tous les autres conteneurs dont un montage bind atteint un dossier dans lequel elle écrit, par exemple « ce chemin est aussi utilisé par nextcloud-db », mais ce n'est qu'un avertissement.

Quelques options apparaissent là où elles s'appliquent : **Laisser arrêté ensuite**, pour examiner un conteneur ou une VM avant qu'il ne tourne de nouveau, et **Restaurer sans GPU ni runtime** sur un hôte qui n'a pas le GPU ou le runtime avec lequel la sauvegarde a été faite.

La restauration s'exécute en arrière-plan. Vous pouvez fermer la fenêtre, et la progression s'affiche aussi sous **En cours**. Une longue restauration affiche un pourcentage et peut être annulée, et une restauration annulée est enregistrée comme annulée, pas comme échouée. Une restauration annulée pendant que le conteneur s'arrête, ou qui ne peut pas supprimer le conteneur, n'a encore rien restauré, donc le conteneur redémarre. Un conteneur qui prend ses volumes d'un autre avec `--volumes-from` les garde, et la restauration refuse de commencer tant que cet autre conteneur n'existe pas.

![La fenêtre de restauration à l'étape Quoi, avec des fichiers isolés cochés.](assets/screenshots/restore/window-what-dark.png#only-dark)
![La fenêtre de restauration à l'étape Quoi, avec des fichiers isolés cochés.](assets/screenshots/restore/window-what-light.png#only-light)

### Où va une restauration dans un dossier {#folders}

**Dossiers de restauration** sous **Paramètres, Restauration** règle le **Dossier de restauration par défaut**, avec un **Sous-dossier par section** si vous le voulez, et une **Exception** pour une section. Les fichiers choisis atterrissent directement dans le dossier cible : un fichier revient seul, un dossier revient avec son contenu, et des choix dans des dossiers différents ne gardent que leur chemin sous le dossier qu'ils partagent. BombVault refuse une cible qui n'est pas sur un stockage monté, car sur Unraid un tel dossier vit en mémoire et disparaît au redémarrage, et il ne restaure jamais dans son propre dossier de données.

## Exemple : récupérer un seul fichier {#example-single-file}

Quelqu'un a modifié le `config.php` de Nextcloud cette nuit et Nextcloud ne démarre plus. La sauvegarde nocturne de 03:00 contient encore le bon fichier. Vous voulez ce fichier, pas tout le conteneur.

1. Ouvrez **Restauration**, choisissez la tuile **Conteneurs** et tapez `nextcloud` dans **Que voulez-vous restaurer ?**.
2. Cliquez sur `nextcloud`. La fenêtre s'ouvre avec la sauvegarde de 03:00 présélectionnée comme recommandée.
3. Laissez **Source** sur **Local**.
4. Sous **Quoi**, choisissez **Fichiers individuels**. Ouvrez les dossiers jusqu'à `config` et cochez `config.php`.
5. Sous **Où**, choisissez **Dans un dossier** et choisissez un dossier, par exemple `user/restore`, soit `/mnt/user/restore` sur l'hôte.
6. Lisez **Ce qui se passe** : le fichier atterrit dans le dossier cible, et rien ne change sur le conteneur. Appuyez sur **Restaurer**.

La fenêtre se termine par **Terminé : les fichiers sont dans /mnt/user/restore**. Vous trouvez le fichier sous `/mnt/user/restore/config.php`, sans les dossiers au-dessus. Comparez-le à celui qui est cassé, recopiez-le dans le dossier appdata et redémarrez Nextcloud.

Pour remettre le fichier directement à sa place, choisissez **Remplacer l'original** à l'étape 5. Gardez **Sauvegarder d'abord l'état actuel** activé, pour que BombVault sauvegarde l'état cassé avant d'écrire, tapez `nextcloud` pour confirmer et appuyez sur **Restaurer**. Nextcloud est arrêté pendant que le fichier choisi est réécrit à sa place, puis redémarré, et seuls les fichiers que vous avez cochés sont écrits. Une restauration qui échoue en cours de route laisse Nextcloud arrêté, car le fichier qu'il lit peut être à moitié écrit, et l'exécution le signale.

![La fenêtre de restauration à l'étape Ce qui se passe, avec Remplacer l'original choisi.](assets/screenshots/restore/window-replace-dark.png#only-dark)
![La fenêtre de restauration à l'étape Ce qui se passe, avec Remplacer l'original choisi.](assets/screenshots/restore/window-replace-light.png#only-light)

## Retrouver un fichier {#find-a-file}

Quand vous connaissez le nom d'un fichier mais pas l'élément ou la sauvegarde qui l'a encore, saisissez le nom dans **Trouver un fichier** et appuyez sur **Rechercher**. Un texte simple peut se trouver n'importe où dans le nom et ignore la casse, donc `invoice` trouve `Invoice-2024.pdf`. Avec `*` ou `?`, le motif doit correspondre au nom entier, donc `*.pdf` trouve tous les PDF. Saisissez seulement le nom, sans dossier.

La recherche lit chaque sauvegarde des conteneurs, des ensembles de dossiers, des jeux de données ZFS et de la clé flash. Chaque résultat montre l'élément, le chemin et chaque sauvegarde qui contient le fichier, de la plus récente à la plus ancienne, avec la date, la taille et l'endroit où elle a été lue. Une sauvegarde où le fichier a la même taille et la même date de modification que dans la précédente indique **inchangé**, ce qui vous permet de voir quand le fichier a changé pour la dernière fois. Un clic sur une sauvegarde ouvre la fenêtre de restauration sur celle-ci, avec **Fichiers individuels** choisi et le fichier coché. Un fichier de la clé flash revient dans le ZIP de la clé flash, car la clé flash ne se restaure qu'en entier.

La recherche prend un moment, car restic parcourt chaque sauvegarde. **Arrêter** l'interrompt, tout comme quitter la page. Sous le champ, elle indique quels endroits elle a lus :

- Les endroits sur ce serveur et sur votre réseau sont toujours parcourus.
- Une sauvegarde présente à plusieurs endroits n'est lue qu'une fois, au premier. Un endroit dont toutes les sauvegardes ont été lues ailleurs indique **déjà parcouru à un autre endroit**.
- Les endroits hors site comme S3, B2 ou SFTP sont laissés de côté, sauf si vous activez **Chercher aussi dans les endroits hors site**. Seules les sauvegardes qu'aucun endroit ici ne contient y sont alors lues, en général les plus anciennes qu'une rétention plus longue garde hors site. La première recherche à un tel endroit peut être longue, et certains fournisseurs facturent les données téléchargées.
- Un endroit qui n'a pas pu être ouvert indique **lecture impossible**, et le (i) à côté dit pourquoi. Les autres endroits sont tout de même parcourus.

Les machines virtuelles sont sauvegardées comme disques entiers, donc les fichiers qu'elles contiennent ne sont pas parcourus. L'auto-sauvegarde, les sauvegardes d'un autre BombVault sous **Autres sources** et celles des serveurs sous **Autres serveurs** ne le sont pas non plus. Une recherche liste les 200 premiers fichiers, donc un nom court comme `log` peut demander quelques lettres de plus.

## Ce qui revient, selon le type {#kinds}

Les **conteneurs** sont recréés à partir de leur définition enregistrée via l'API Docker, avec leur entrypoint, leur nom d'hôte, leurs réglages d'arrêt, leurs volumes et montages, leurs limites de ressources, leur pilote de journaux, leurs réglages DNS et leurs liens hérités. Un conteneur revient sur l'image avec laquelle il tournait au moment de la sauvegarde, pas sur une plus récente tirée plus tard, et une image manquante est d'abord tirée, avec l'identifiant de **Registres de containers** sous **Paramètres, Restauration**. Son GPU ou son runtime (`--gpus`, `--runtime=nvidia`) revient aussi. Sur un hôte sans ce pilote ou ce runtime, la restauration le dit et propose **Restaurer sans GPU ni runtime**. Un lien vers un conteneur qui manque, ou qui est arrêté pendant que le conteneur restauré démarre, est omis, et l'historique des exécutions le dit. Une restauration qui échoue après la suppression du conteneur le remet en place, arrêté.

Une sauvegarde peut contenir des dossiers que le conteneur n'a plus sélectionnés, par exemple une sauvegarde plus ancienne prise avant qu'un dossier disparaisse. Un dossier qui a disparu ou qui est vide revient. Un dossier qui contient maintenant des fichiers reste tel quel, car vous l'avez peut-être décoché exprès, et le contrôle avant la restauration ainsi que l'historique des exécutions le nomment. Récupérez-le avec **Fichiers individuels** ou **Dans un dossier**.

Les **VMs** voient leur XML défini de nouveau via SSH et leurs disques et leur NVRAM UEFI rattachés, même après la suppression de la VM. Voir [Sauvegardes de VM](vm-backup-ssh-setup.md) pour les VMs avec des instantanés Unraid et des disques sur des zvols.

Les **ensembles de dossiers** reviennent avec leurs propriétaires, leurs modes et leurs horodatages tels que restic les stocke. Là où la cible refuse seulement les propriétaires, comme le fait `/mnt/user`, l'exécution se termine par une note qui le dit. BombVault compare alors les fichiers avec la sauvegarde, et un fichier qui n'est pas arrivé fait échouer la restauration.

La **clé flash** ne touche jamais le `/boot` en service. La restauration est un téléchargement appelé `flash-<id>.zip`, prêt à être déposé dans l'Unraid USB Creator. Le ZIP contient `APP_KEY`, donc le télécharger demande un mot de passe de connexion et une connexion sur l'instance. La fenêtre liste aussi les plugins de chaque sauvegarde de la clé flash avec leur version et leur taille, et peut en remettre un seul dans la clé flash en service : son fichier `.plg`, son dossier sous `config/plugins` et les fichiers de paquet que la sauvegarde contient. Unraid l'installe au prochain démarrage, ou tout de suite sous **Plugins, Install Plugin**.

Les **jeux de données ZFS** ont leurs propres cibles et gardent leurs propriétés ZFS, voir [Restaurer](zfs-datasets.md#restore).

L'**auto-sauvegarde** ne revient que par l'assistant d'urgence, qui redémarre BombVault, si bien que la base de données en service n'est jamais écrasée sous un descripteur ouvert.

Les **dumps de base de données** ne sont jamais rechargés tout seuls. Une ligne sous **Sauvegardes SQL de la base** peut être téléchargée, enregistrée dans un dossier ou importée dans une base fraîchement démarrée. Voir [Dumps de base de données](backups.md#database-dumps).

## Restaurer plusieurs éléments à la fois {#several}

Sur la page Restauration, choisissez des éléments comme vous choisissez des lignes dans la liste Sauvegardes : Ctrl+clic, Maj+clic, Ctrl+A, un appui long ou **Sélectionner**. **Restaurer** ouvre alors une fenêtre pour tous.

- **Quelle sauvegarde** : **Recommandée** prend pour chaque élément la sauvegarde que sa propre fenêtre recommanderait. **Un même instant pour tous** prend pour chaque élément sa sauvegarde la plus récente à un **Instant** que vous choisissez ou avant, par exemple la veille au soir d'un incident.
- **Où** : **À côté de l'original** ou **Remplacer l'original**, avec **Sauvegarder d'abord l'état actuel**.

Chaque élément est contrôlé comme pour une restauration isolée, puis ils s'exécutent l'un après l'autre. Chaque ligne montre comment la sienne s'est passée : **En attente**, **En cours**, **Restauré**, **Échec** ou **Laissé de côté**. **Arrêter après celui-ci** laisse la restauration en cours se terminer et n'en démarre plus. La clé flash arrive en ZIP à télécharger, et les jeux de données ZFS et l'auto-sauvegarde sont restaurés un par un.

Quand certains éléments ont échoué ou ont été arrêtés, **Réessayer les échecs** les liste et lance une nouvelle restauration pour eux seuls, depuis les mêmes sauvegardes et avec les mêmes choix. Si la sauvegarde d'un élément a disparu, il refuse et nomme l'élément. Le bouton figure aussi dans les détails d'une telle exécution dans l'historique, et une nouvelle tentative qui échoue encore propose la même chose.

![Restaurer plusieurs éléments : une ligne par élément avec sa progression.](assets/screenshots/restore/several-dark.png#only-dark)
![Restaurer plusieurs éléments : une ligne par élément avec sa progression.](assets/screenshots/restore/several-light.png#only-light)

## Restaurer une stack {#stacks}

Un clic sur une stack dans la carte **Stacks** ouvre **Restaurer la stack**. Elle restaure chaque membre depuis sa dernière sauvegarde en même temps, et avec **Démarrer dans l'ordre des dépendances après la restauration** elle les démarre dans leur ordre `depends_on` : bases de données et caches d'abord, puis l'application. Quand le dossier de projet d'un membre manque à l'endroit que vous avez choisi, la fenêtre propose l'état depuis Local à la place.

BombVault vérifie d'abord les membres et le dossier de projet, et une restauration qui ne pourrait pas aboutir ne change rien. Sinon, il arrête les membres en marche, les applications avant leurs bases de données, puis écrit le dossier de projet, puis restaure les membres. Si le dossier de projet ne revient pas, les membres sont tout de même restaurés mais restent arrêtés, car le dossier peut être à moitié écrit et c'est là que se trouvent en général les montages bind d'un membre. L'exécution de chaque membre le signale.

Une base de données qui n'a que des dumps de base de données et aucune sauvegarde de fichiers, et dont le conteneur et le volume nommé ont disparu, revient sans ses données. Le contrôle le signale avant la restauration. Elle reste arrêtée, tout comme les conteneurs qui en dépendent, pour qu'aucune application ne lance sa configuration initiale sur une base vide. Démarrez-la, importez un dump et démarrez les autres. Voir [Dumps de base de données](backups.md#database-dumps).

## Autres sources {#other-sources}

- **Depuis un ancien dossier de sauvegarde** ouvre le dépôt d'un autre BombVault qui ne tourne plus, sur un disque ou dans une destination hors site, avec son kit de récupération, son mot de passe de connexion ou son `APP_KEY` saisie. La session est en lecture seule et ne vit qu'en mémoire. Voir [Depuis un ancien dossier de sauvegarde](offsite-recovery.md#restore-from-another-bombvault-repo).
- **Importer depuis le plugin Appdata.Backup** lit le dossier de sauvegarde du plugin. Chaque archive de conteneur devient un point de restauration de son conteneur, daté du moment où le plugin l'a faite. Les archives déjà importées sont ignorées, et les archives elles-mêmes ne sont que lues. Le conteneur a d'abord besoin d'une sauvegarde dans BombVault, pour que la restauration ait sa définition. La rétention laisse les points de restauration importés tranquilles, supprimez-en donc un vous-même quand vous n'en avez plus besoin.
- **Tâches de Duplicati, Duplicacy ou Borg** transforme les tâches de sauvegarde de ces outils en ensembles de dossiers. Seuls leurs paramètres sont lus. Les anciennes sauvegardes restent avec l'ancien outil, et BombVault commence par une première sauvegarde bien à lui. Aucun de ces outils n'a besoin d'être installé ici.
    - **Depuis Duplicati** : dans Duplicati, exportez chaque tâche dans un fichier sans mot de passe, puis choisissez les fichiers `.json`. Un export qui inclut les mots de passe apporte aussi les identifiants de la destination.
    - **Depuis Duplicacy** : choisissez le dossier de Duplicacy Web qui contient `duplicacy.json`, ou un dossier que vous sauvegardez avec la ligne de commande de Duplicacy et qui contient `.duplicacy`. Les clés que la ligne de commande a enregistrées dans `.duplicacy/preferences` sont reprises. Duplicacy Web garde ses identifiants chiffrés, la fenêtre vous les demande donc.
    - **Depuis borgmatic** : choisissez le dossier qui contient la configuration borgmatic, par exemple `/etc/borgmatic.d` ou le dossier de configuration d'un conteneur borgmatic. Chaque fichier `.yaml` qu'il contient est lu, et chaque dépôt vers lequel un fichier sauvegarde devient une tâche à part entière. Le format actuel fonctionne, tout comme l'ancien avec les sections `location:` et `retention:`, de même que `!include`, `constants`, `exclude_from` et `patterns_from` quand leurs fichiers se trouvent à côté de la configuration. borgmatic confie le planning à cron ou à un timer systemd, donc les ensembles suivent le planning de Dossiers.
    - **Depuis Vorta** : dans Vorta, exportez chaque profil sans son mot de passe, puis choisissez les fichiers `.json`. Une sauvegarde à heure fixe est reprise comme planning quotidien. Un intervalle est repris s'il vaut 1, 2, 3, 4, 6, 8 ou 12 heures, ou un nombre de minutes qui divise une heure sans reste. Les modèles d'exclusion de Vorta ne figurent pas dans l'export, chacun apparaît donc comme une note.

    Rien n'est créé tant que vous n'avez pas vu l'aperçu. Chaque dossier source devient un ensemble de dossiers, avec le dossier de ce serveur où il a été trouvé, les exclusions qui ont pu être reprises, la limite de taille issue du `--skip-files-larger-than` de Duplicati et le planning. Si l'ancien outil tournait dans son propre conteneur et qu'un dossier est introuvable, c'est vous qui le choisissez. Les sauvegardes vont vers une nouvelle destination, dans un dossier `bombvault` à l'intérieur de l'ancienne destination, que celle-ci soit un dossier local, S3, SFTP, un remote rclone ou Backblaze B2 via son adresse S3. Pour Borg, le dossier `bombvault` se place à côté du dépôt Borg, dans le dossier qui le contient. Un dépôt que Borg atteignait par SSH devient une destination SFTP, ce serveur doit donc aussi proposer SFTP. BombVault ne lit pas les archives Borg : elles restent dans leur dépôt, et c'est Borg qui les restaure. Les identifiants trouvés dans le fichier sont enregistrés avec vos autres identifiants, et ceux qui manquent vous sont demandés. Des notes sous chaque tâche indiquent ce qui n'a pas été repris, comme les règles d'inclusion, les expressions régulières, la durée de conservation des sauvegardes, les dumps de base de données et l'ancien mot de passe de chiffrement, dont BombVault n'a pas besoin.

## Autres serveurs {#other-servers}

Dans un [dépôt partagé](offsite-recovery.md#shared-repository), chaque clé ouvre les sauvegardes de tous les serveurs, la page Restauration liste donc les autres membres sous **Autres serveurs**, chacun avec son nom, son hôte, son nombre d'éléments et le moment de sa sauvegarde la plus récente. Un hôte qui n'appartient à aucun serveur que celui-ci connaît apparaît comme **Un serveur que celui-ci ne connaît pas**. Un clic ouvre **Sauvegardes de** suivi du nom du serveur, en lecture seule et sans rien à saisir. Les ensembles de dossiers et les jeux de données ZFS vont dans un dossier de votre choix. Les conteneurs et les VMs reviennent comme simples fichiers dans un dossier, car l'autre serveur scelle leurs définitions avec sa propre clé. Les propres sauvegardes de ce serveur dans le dépôt partagé se trouvent dans l'onglet **Sauvegardes** de chaque élément.

## Nœuds {#nodes}

Les éléments d'un [nœud](nodes.md) se restaurent depuis leurs pages sous **Sauvegardes**, pas depuis cette page. **Restaurer** à côté d'une sauvegarde, là-bas, restaure l'élément sur le nœud et remplace ce qui s'y trouve. Une copie que cette instance a rapatriée d'un nœud qui [garde ses sauvegardes lui-même](nodes.md#keep-on-node) est listée ici sous **Autres sources**, comme [Ce que ce serveur a rapatrié](offsite-recovery.md#restore-what-was-fetched). Quand le serveur du nœud a disparu, réinstallez BombVault et choisissez **Reconnecter** sur la carte du nœud : la nouvelle instance saisit les douze mots, récupère la clé du nœud par le groupe, et ses sauvegardes s'ouvrent de nouveau. Un nœud ajouté avec un fichier compose revient avec le même `APP_KEY` et le même `NODE_HOME`. Le chapitre **Nodes** du [kit de récupération](offsite-recovery.md#recovery-kit) les ouvre aussi avec restic seul.

## Après une restauration {#after}

Une copie restaurée à côté de l'original est listée sous **Sauvegardes** comme exclue, elle ne compte donc pas comme une tâche ouverte. Ajoutez-la au planning si vous voulez la garder. Un conteneur ou une VM qui tournait au moment de la sauvegarde revient en marche, un qui était arrêté reste arrêté. Sur Unraid, un conteneur restauré réapparaît dans l'onglet Docker comme une application normale et modifiable, et une VM dans le VM Manager avec ses disques et sa NVRAM rattachés.
