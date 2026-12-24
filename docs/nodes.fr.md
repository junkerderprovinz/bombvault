# Nœuds

Un nœud est un autre BombVault qui a rejoint le vôtre avec la phrase de douze mots, par exemple sur un VPS, sur un petit serveur chez un ami ou sur un ordinateur équipé de l'[application de bureau](desktop.md). Le BombVault qu'il a rejoint, appelé **instance d'attache** sur cette page, peut planifier ses sauvegardes : ce qu'il sauvegarde, quand, et où vont les sauvegardes. Vous le gérez depuis l'interface web de l'instance d'attache, à côté de vos propres éléments.

![La carte du nœud vps-falkenstein sur la page Instances : Connectée, sa version, ses sauvegardes sur le serveur récepteur et quand chaque section sauvegarde.](assets/screenshots/nodes/card-dark.png#only-dark)
![La carte du nœud vps-falkenstein sur la page Instances : Connectée, sa version, ses sauvegardes sur le serveur récepteur et quand chaque section sauvegarde.](assets/screenshots/nodes/card-light.png#only-light)

## Comment ça marche {#how-it-works}

- **Le nœud crée sa propre clé.** Quand l'instance d'attache le prend en charge, le nœud crée la clé dont dérivent son lien et ses sauvegardes, et en remet une copie à l'instance d'attache par le groupe, scellée pour elle seule. Avec cette copie, l'instance d'attache joint le nœud et ouvre ses sauvegardes.
- **Le nœud n'a besoin d'aucun port ouvert.** L'instance d'attache et le nœud se parlent par le relais, sur un lien privé qui leur est propre. L'instance d'attache lance chaque appel et le signe, et le nœud ne lui envoie rien d'autre que son bonjour. La seule destination qui demande un port ouvert est [garder les sauvegardes sur le nœud](#keep-on-node).
- **Les sauvegardes ne passent jamais par le relais.** Le nœud les envoie directement à l'endroit que vous avez choisi : le serveur récepteur de l'instance d'attache, l'une de ses destinations ou un rest-server sur le nœud lui-même.
- **L'instance d'attache planifie les sauvegardes du nœud.** Tant qu'elle planifie un nœud, elle lance ses sauvegardes, suit leur déroulement et envoie les alertes. Avec **Laisser ce serveur planifier** désactivé, le nœud reste membre du groupe et sauvegarde selon son propre planning.
- **Un serveur sauvegarde des conteneurs et des ensembles de dossiers, un ordinateur sauvegarde des dossiers.** Les VMs, la clé flash, les jeux de données ZFS et l'auto-sauvegarde restent réservés aux installations complètes.
- **Les nœuds ajoutés avec un fichier compose continuent de fonctionner.** Un tel nœud garde son `APP_KEY` et son `NODE_HOME`, et cette page s'applique aussi à lui. Les nouveaux nœuds rejoignent avec la phrase.

Le lien passe par le relais propre de l'instance d'attache quand son groupe en a un, et sinon par le relais du projet.

## Avant de commencer {#before-you-start}

- **Un mot de passe de connexion sur l'instance d'attache.** Les douze mots ne s'affichent qu'après une nouvelle connexion avec le mot de passe, voir [Connexion](configuration.md#login). Libérer un nœud et ouvrir ses éléments demandent aussi une connexion.
- **BombVault sur la nouvelle instance.** Sur un serveur, installez-le comme le décrit [Premiers pas](getting-started.md#generic-docker-host). Sur un ordinateur Windows ou Linux, installez l'[application de bureau](desktop.md#install). Un BombVault qui a ses propres nœuds ne peut pas devenir lui-même un nœud.
- **Un endroit pour les sauvegardes**, l'un des trois décrits sous [Où vont les sauvegardes](#placement). Le serveur récepteur est le choix le plus sûr, car le nœud ne peut rien y supprimer.

## Ajouter un nœud {#add}

1. Sur l'instance d'attache, ouvrez **Instances** et choisissez **Ajouter** en bas à droite.
2. **Type.** Choisissez **Serveur avec BombVault** ou **Ordinateur**, puis **Suivant**. Tant que la section **Jeux de données ZFS** est activée, la fenêtre propose aussi **Serveur ZFS**, qui ne fait pas tourner BombVault et se joint par SSH, voir [Envoyer vers un serveur ZFS](zfs-datasets.md#replica-push).
3. **Phrase.** Choisissez **Afficher la phrase** et reconnectez-vous si l'instance d'attache le demande. Les douze mots apparaissent, et **Copier** les place dans le presse-papiers. Si l'instance d'attache n'est encore dans aucun groupe, choisissez plutôt **Générer une phrase**. Saisissez ensuite les mots sur la nouvelle instance :

    - **Sur un serveur**, ouvrez l'interface web de BombVault sur ce serveur, allez dans **Paramètres, Appairage**, choisissez **Saisir une phrase** et entrez les douze mots.
    - **Sur un ordinateur**, choisissez **Se connecter à mon serveur** au premier démarrage de l'application de bureau, ou plus tard **Saisir une phrase** sous **Paramètres, Appairage**, voir [Rejoindre un serveur](desktop.md#join).

    La fenêtre attend avec **En attente de l'arrivée du serveur…** puis affiche **vps-helsinki a rejoint ce serveur.** Choisissez **Suivant**.

4. **Planification.** **Laisser ce serveur planifier** est activé. Choisissez où vont les sauvegardes et remplissez ce que cet endroit demande. **Sauvegarde chaque jour à** est l'heure à laquelle les deux sections démarrent. L'instance d'attache propose une demi-heure après ses propres sauvegardes de conteneurs, pour que les deux ne sollicitent pas les mêmes disques en même temps. Vous pourrez plus tard donner à chaque section son propre planning sur la carte.

    ![L'étape de planification : le serveur récepteur choisi, Adresse pour les nœuds remplie avec une adresse https, et Sauvegarde chaque jour à 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![L'étape de planification : le serveur récepteur choisi, Adresse pour les nœuds remplie avec une adresse https, et Sauvegarde chaque jour à 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Choisissez **Terminé**. L'instance d'attache enregistre le planning, indique au nœud où vont ses sauvegardes, vérifie qu'il les atteint et affiche **Les sauvegardes vont vers https://backup.tower.example.org.**

Avec **Laisser ce serveur planifier** désactivé, **Terminé** laisse le nœud membre du groupe, et il continue selon son propre planning. Sa carte a le même interrupteur pour activer la planification plus tard. Tant que l'instance d'attache planifie le nœud, le planning propre du nœud saute ses conteneurs et ses dossiers, et c'est l'instance d'attache qui les démarre.

Un ordinateur fonctionne de la même façon, à deux différences près : il ne sauvegarde que des dossiers, donc **Sauvegarde chaque jour à** lance ses dossiers, et il ne peut pas garder ses sauvegardes lui-même. Si l'adresse du serveur récepteur ne fonctionne qu'à l'intérieur de votre réseau domestique, l'étape le signale. Un portable loin de chez vous retient alors ses sauvegardes jusqu'à ce qu'il soit de retour ou connecté par un VPN.

### Exemple : un VPS qui sauvegarde vers le serveur récepteur {#example-vps}

L'instance d'attache est un serveur Unraid appelé `tower` qui fait tourner le [serveur récepteur](offsite-recovery.md#receiving-server). Un reverse proxy le publie sous `https://backup.tower.example.org`. Le VPS `vps-helsinki` fait tourner Nextcloud et Caddy, avec leurs données sous `/srv/appdata`.

1. Sur le VPS, démarrez BombVault avec le fichier compose générique, son volume Host Data et `HOST_SOURCE_ROOT` réglés sur `/srv/appdata` et un `APP_KEY` qui lui est propre, voir [Le seul réglage obligatoire](getting-started.md#the-one-required-setting). Le port est lié à `127.0.0.1`, l'interface web reste donc hors d'Internet :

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
          APP_KEY: "<64 hex characters>"
          PLATFORM: generic
          HOST_SOURCE_ROOT: /srv/appdata
        ports:
          - "127.0.0.1:3443:3443"
    ```

2. `docker compose up -d`, puis ouvrez un tunnel avec `ssh -L 3443:localhost:3443 vps-helsinki` et ouvrez `https://localhost:3443` sur votre ordinateur.
3. Sur `tower` : **Instances**, **Ajouter**, **Serveur avec BombVault**, **Suivant**, **Afficher la phrase**. Sur le VPS : **Paramètres, Appairage**, **Saisir une phrase**, puis entrez les douze mots.
4. Quelques secondes plus tard, la fenêtre sur `tower` affiche **vps-helsinki a rejoint ce serveur.** Choisissez **Suivant**.
5. Choisissez **Le serveur récepteur de cette instance** et saisissez `https://backup.tower.example.org` sous **Adresse pour les nœuds**. Les conteneurs de l'instance d'attache se sauvegardent à 02:30, la fenêtre propose donc 03:00. Gardez cette heure et choisissez **Terminé**.
6. À 03:00, l'instance d'attache lance les sauvegardes du nœud. Le lendemain matin, la carte de `vps-helsinki` sous **Instances** montre sa dernière sauvegarde, et **Sauvegardes** liste ses conteneurs dans une section à part.

La façon dont BombVault trouve les données d'un conteneur sur un simple hôte Docker est décrite sous [Détection des sources de sauvegarde](configuration.md#backup-source-detection).

## Où vont les sauvegardes {#placement}

Chaque nœud a une seule destination pour ses deux sections. **Changer la destination** sur sa carte la modifie une fois le nœud en ligne. Le nouvel endroit reçoit de nouveaux dépôts, et les sauvegardes de l'ancien endroit restent où elles sont.

### Le serveur récepteur de cette instance {#to-receiver}

Le nœud écrit sur le serveur récepteur de l'instance d'attache en mode ajout seul : il peut ajouter des sauvegardes mais pas en supprimer. Il y reçoit un identifiant à lui, au nom du nœud, et un dépôt par section dans son propre dossier. L'instance d'attache ajoute sa propre clé à chaque dépôt et les élague elle-même, puisque le nœud ne le peut pas.

Si l'instance d'attache n'a pas encore de serveur récepteur, l'étape le dit et propose **Configurer le serveur récepteur**. L'instance d'attache n'a besoin d'aucun groupe pour cela. Choisissez un dossier sur un partage et un port, puis **Configurer et continuer**, et **Terminé** dès que la fenêtre montre le serveur : l'étape continue alors avec lui. Les détails sont sous [Serveur récepteur](offsite-recovery.md#receiving-server).

Le nœud joint le serveur à l'**Adresse pour les nœuds**, que vous réglez à l'étape de planification ou dans la fenêtre **Serveur récepteur**. Un nœud envoie le plus souvent depuis Internet, l'adresse doit donc être l'une de celles-ci :

- `https://`, par exemple derrière un reverse proxy, Pangolin ou un tunnel. Si le serveur présente son propre certificat au lieu d'un certificat d'une autorité publique, collez-le au format PEM sous **Certificat**.
- `http://` avec une adresse IP privée, comme `10.0.0.5` sur un lien WireGuard ou `100.101.102.103` sur Tailscale.

Un simple `http://` vers une adresse publique est refusé, car le nœud enverrait ses sauvegardes en clair à travers Internet. Quand vous changez l'adresse, l'instance d'attache prévient chaque nœud qui utilise le récepteur, et un nœud absent l'apprend dès son retour.

### Une destination {#to-location}

Le nœud écrit sur une destination de l'instance d'attache qu'il peut joindre lui-même : un service S3 ou un serveur REST, en `https://` ou à une adresse privée. Ses dépôts s'y trouvent dans `bombvault-node-<node id>-containers` et `bombvault-node-<node id>-files`.

Le nœud se connecte avec des [identifiants enregistrés](offsite-recovery.md#sign-ins) créés pour lui, qui doivent être différents de ceux avec lesquels l'instance d'attache écrit sur la destination. Ajoutez-en d'abord si la fenêtre indique qu'il n'y en a pas. Avec ces identifiants, le nœud peut en général supprimer ce qui se trouve sur la destination, contrairement au serveur récepteur, et la fenêtre le signale.

### Les garder sur le nœud {#keep-on-node}

Le nœud garde ses sauvegardes lui-même, derrière son propre rest-server en mode ajout seul, et l'instance d'attache rapatrie une copie de chaque section dans son propre stockage. Cela convient à un serveur auquel l'instance d'attache ne peut offrir aucune place. C'est la seule destination qui demande un port ouvert, et un ordinateur ne la propose pas.

![L'étape de planification avec Les garder sur le nœud choisi, l'adresse https://203.0.113.7:8443 et la remarque sur le port ouvert.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![L'étape de planification avec Les garder sur le nœud choisi, l'adresse https://203.0.113.7:8443 et la remarque sur le port ouvert.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. Sous **Adresse du nœud**, saisissez l'adresse à laquelle l'instance d'attache joint le nœud : son adresse publique et un port libre, comme `https://203.0.113.7:8443`, sans dossier derrière. N'utilisez `http://` qu'avec une adresse privée, comme ci-dessus.
2. Le nœud démarre le conteneur `bombvault-node-rest-server` sur ce port, avec ses dépôts dans le dossier `bombvault-node` sous Host Data. En `https://`, il crée un certificat pour cette adresse, et l'instance d'attache l'épingle.
3. Ouvrez le port dans le pare-feu du nœud, pour que l'instance d'attache puisse le joindre. Un port déjà pris par un autre conteneur sur le nœud est refusé, avec le nom de ce conteneur.

L'instance d'attache rapatrie une section juste après la fin des sauvegardes du nœud pour cette section, et en secours toutes les heures et quart, même avec **Rapatriement** désactivé. Ce que l'instance d'attache a rapatrié reste chez elle comme toute [copie rapatriée](offsite-recovery.md#receiver), même après le départ du nœud. Le nœud élague ses propres dépôts quand l'instance d'attache le lui demande, puisque son rest-server n'accepte aucune suppression, et ses ensembles de dossiers laissent de côté le dossier `bombvault-node`, pour qu'il ne sauvegarde jamais ses propres sauvegardes.

### Copies hors site avec celles de l'instance d'attache {#copy-onward}

Activez **Copier hors site avec les sauvegardes de cette instance** à l'étape de planification ou sous **Changer la destination**, et l'instance d'attache copie les conteneurs et les ensembles de dossiers du nœud vers les destinations où ses propres Conteneurs et Dossiers se copient, selon le même planning. Le nœud n'a besoin pour cela d'aucun dossier ni d'aucun planning de copie à lui.

- Les copies se trouvent dans les mêmes dépôts que les copies de l'instance d'attache, sous l'hôte du nœud. Les règles de l'instance d'attache pour la destination n'y touchent pas, et l'instance d'attache les conserve selon la règle du nœud, celle-là même selon laquelle elle [élague les sauvegardes du nœud](#schedule).
- L'instance d'attache lit les dépôts du nœud avec sa propre clé et écrit avec ses propres identifiants pour la destination. Le nœud ne reçoit aucun nouvel identifiant, et le serveur récepteur reste en ajout seul. Pour un nœud qui garde ses sauvegardes lui-même, l'instance d'attache copie ce qu'elle a rapatrié.
- Les dépôts du nœud ont leurs propres réglages de chunker, si bien que leurs copies partagent peu de données avec celles de l'instance d'attache sur la destination.
- Sur une destination en ajout seul, rien n'est élagué, comme pour les propres copies de l'instance d'attache. Un [dépôt partagé](offsite-recovery.md#shared-repository) ne reçoit aucune copie d'un nœud, car son propriétaire l'élague selon les règles des serveurs du groupe.
- La carte montre **Les copies vont vers** et les destinations. Une copie qui échoue compte comme une erreur sur la carte et envoie une alerte, voir [Surveiller vos nœuds](#watch).
- Une fois l'interrupteur désactivé, l'instance d'attache ne copie plus rien. Les copies déjà présentes restent, et les règles de l'instance d'attache n'y touchent toujours pas.

#### Exemple : un VPS copié vers B2 avec les conteneurs de l'instance d'attache {#example-copy-onward}

`tower` garde 7 sauvegardes de chaque conteneur sous **Durée de conservation** et copie ses Conteneurs vers un bucket B2 chaque nuit à 04:00. Le bucket garde les 14 dernières. `vps-helsinki` sauvegarde sur le serveur récepteur de tower, où ses sauvegardes sont élaguées selon les mêmes 7. Avec l'interrupteur activé, tower copie aussi les conteneurs du VPS vers le bucket à 04:00. Le bucket contient alors 14 sauvegardes de tower pour chaque conteneur et 7 pour chacun de ceux du VPS.

## Quand les nœuds sauvegardent {#schedule}

L'instance d'attache tient le planning de chaque nœud qu'elle planifie. La carte montre un planning par section, comme **Conteneurs** *Tous les jours à 2:00* et **Dossiers** *Hebdomadaire (dim.) à 4:00*, et la carte d'un ordinateur montre **Dossiers** seulement. Un clic ouvre le même éditeur que sous [Plannings](schedules.md#plans), et une modification est enregistrée aussitôt.

![Le planning des conteneurs d'un nœud ouvert depuis sa carte, avec Désactivé, Quotidien, Hebdomadaire, Tous les N jours et Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Le planning des conteneurs d'un nœud ouvert depuis sa carte, avec Désactivé, Quotidien, Hebdomadaire, Tous les N jours et Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **Un nœud qui était absent** lance les sauvegardes manquées dès son retour. L'instance d'attache vérifie toutes les cinq minutes. Un ordinateur qui était éteint ou en veille fait de même.
- **Un nœud occupé** est sollicité de nouveau cinq minutes plus tard.
- **Un ordinateur retient une sauvegarde due** tant qu'il fonctionne sur batterie, se trouve sur un réseau facturé à l'usage, a été mis en pause par quelqu'un devant lui ou ne peut pas atteindre l'endroit où vont ses sauvegardes. Sa carte affiche alors **Sauvegarde en attente** avec la raison, comme **Sur batterie**, à côté de **Dernière sauvegarde**.
- **Pendant que l'instance d'attache élague** les anciennes sauvegardes d'un nœud, le nœud ne lance rien avant qu'elle ait fini. Sur le serveur récepteur et sur le nœud lui-même, cette fenêtre s'ouvre chaque dimanche à 03:00 et dure jusqu'à six heures. Sur une destination, elle suit le planning de copie hors site de l'instance d'attache pour cette destination. L'instance d'attache conserve les sauvegardes selon sa propre règle pour la section sous **Durée de conservation**, ou selon la règle de la destination quand elle en a une.
- **Dans la liste des exécutions du nœud**, les sauvegardes et les restaurations lancées par l'instance d'attache apparaissent comme lancées par elle.

## Surveiller vos nœuds {#watch}

La carte **Nœuds** de l'aperçu résume vos nœuds : combien sont connectés, et lesquels ont des erreurs ou des anomalies ouvertes ou sont inactifs. Elle apparaît dès que vous avez un nœud. Un clic mène à **Instances**, où chaque nœud a sa propre carte avec sa dernière sauvegarde et ses erreurs.

![La carte Nœuds de l'aperçu : un nœud sur trois connecté, deux erreurs, une anomalie et un nœud inactif.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![La carte Nœuds de l'aperçu : un nœud sur trois connecté, deux erreurs, une anomalie et un nœud inactif.](assets/screenshots/nodes/overview-card-light.png#only-light)

L'instance d'attache envoie une alerte par épisode via ses [canaux de notification](notifications.md), et la suivante seulement une fois cet épisode terminé :

- **Une sauvegarde a échoué**, par exemple *BombVault: vps-helsinki: backup failed*, avec l'élément et la raison. Une sauvegarde ultérieure de cet élément qui réussit met fin à l'épisode.
- **Le nœud est injoignable**, par exemple *BombVault: vps-helsinki is out of reach*. L'instance d'attache attend le délai de l'interrupteur d'homme mort le plus court parmi les dépôts du nœud, 26 heures sauf si vous le changez, ou 6 heures tant que le nœud n'a pas encore de destination.
- **Une copie hors site a échoué**, par exemple *BombVault: vps-helsinki: off-site copy failed*, quand l'instance d'attache n'a pas pu copier les sauvegardes du nœud vers l'une de ses destinations. La prochaine copie qui aboutit met fin à l'épisode.

La surveillance du récepteur de l'instance d'attache s'occupe aussi de chaque dépôt d'un nœud, avec un interrupteur d'homme mort et un `restic check` quotidien à 04:00, voir [Récepteur et rapatrieur](offsite-recovery.md#receiver).

## Les éléments d'un nœud {#entries}

Sous **Sauvegardes**, les listes Conteneurs et Dossiers ont une section pour chaque nœud, sous vos propres éléments, et un ordinateur n'en a une que dans la liste Dossiers. Le conteneur du nœud lui-même n'y figure pas. **Sauvegarder maintenant** dans le menu d'un élément lance sa sauvegarde sur le nœud, et **Ouvrir** ouvre sa page.

Dans la section d'un nœud de la liste Dossiers, **Ajouter un jeu de dossiers** ajoute un jeu de dossiers sur le nœud, et **Modifier** dans le menu d'un jeu le change. Les deux ouvrent la même fenêtre que pour vos propres jeux. Le sélecteur de dossiers de cette fenêtre parcourt les dossiers du nœud, mais n'y crée pas de nouveaux dossiers.

![La section du nœud vps-falkenstein dans la liste Conteneurs : nextcloud, nextcloud-db, caddy et uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![La section du nœud vps-falkenstein dans la liste Conteneurs : nextcloud, nextcloud-db, caddy et uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

La page d'un élément d'un nœud affiche **Sur** suivi du nom du nœud et liste ses sauvegardes. **Restaurer** sur l'une d'elles restaure l'élément sur le nœud et remplace ce qui s'y trouve. Un conteneur est arrêté pour cela, comme sur l'instance d'attache.

![La page de nextcloud sur vps-falkenstein avec ses sauvegardes et un bouton Restaurer à côté de chacune.](assets/screenshots/nodes/entry-dark.png#only-dark)
![La page de nextcloud sur vps-falkenstein avec ses sauvegardes et un bouton Restaurer à côté de chacune.](assets/screenshots/nodes/entry-light.png#only-light)

Par l'instance d'attache, vous atteignez une liste fixe de routes du nœud : ses conteneurs, ses ensembles de dossiers, ses exécutions et ses anomalies, ainsi que leur sauvegarde et leur restauration. Les réglages, les clés et le stockage du nœud restent hors de portée, et rien sur cette liste ne supprime quoi que ce soit. Voir [Les nœuds dans l'API](api.md#nodes).

## Reconnecter et libérer {#replace-release}

**Reconnecter** sur la carte d'un nœud affiche de nouveau les douze mots, après une connexion avec le mot de passe. Servez-vous-en quand le nœud a été réinstallé, sur le même serveur ou sur un autre : installez-y BombVault, saisissez les mots sous **Paramètres, Appairage** et éteignez l'ancien serveur s'il tourne encore. Le nœud récupère sa clé par le lien du groupe et retrouve ses sauvegardes. L'instance d'attache conserve de chaque nœud ses ensembles de dossiers, ses conteneurs avec ce qu'il faut pour les recréer et ses exécutions, et lui rend tout cela avant la sauvegarde suivante, si bien que le nœud peut restaurer un conteneur qui n'existe plus. Sur un nouveau serveur, un nœud qui garde ses sauvegardes lui-même démarre avec des dépôts vides. Ses sauvegardes antérieures restent dans les copies que l'instance d'attache a rapatriées.

Un BombVault qui tournait seul avant de prendre la place du nœud continue selon son propre planning, et sa carte indique qu'il attend d'être planifié. Dès que vous activez **Laisser ce serveur planifier**, ses sauvegardes vont là où allaient celles de l'ancien nœud, et l'instance d'attache lui rend ce qu'elle a gardé.

Un nœud ajouté avec un fichier compose revient avec ce même fichier : le même `APP_KEY` et le même `NODE_HOME` en refont le même nœud. Deux serveurs avec le même `APP_KEY` comptent comme un seul nœud, ne les faites donc jamais tourner tous les deux.

**Libérer** laisse partir un nœud. Il cesse de recevoir des ordres de l'instance d'attache et ne sauvegarde plus rien pour elle. Ses sauvegardes restent où elles sont, tout comme chaque copie que l'instance d'attache a rapatriée. Son identifiant sur le serveur récepteur disparaît, et l'instance d'attache cesse de surveiller ses dépôts. Un nœud absent au moment où vous le libérez garde sa carte avec **Libération en cours** jusqu'à ce qu'il l'apprenne. Pour que l'instance d'attache le planifie de nouveau, ajoutez-le avec **Ajouter** comme nouveau nœud.

## Sécurité {#security}

Si l'instance d'attache est prise, l'attaquant contrôle aussi ses nœuds, et un nœud serveur tient Docker sur son serveur, ce qui revient à root sur ce serveur. Protégez l'instance d'attache par un mot de passe et gardez-la à l'écart d'Internet. Si un nœud est pris, l'attaquant n'obtient ni autre nœud, ni dépôt d'un autre nœud, et ne peut pas effacer l'historique sur le serveur récepteur. Les détails se trouvent sous [Les nœuds dans le modèle de sécurité](configuration.md#nodes).

Le [kit de récupération](offsite-recovery.md#recovery-kit) contient un chapitre **Nodes** avec la clé de chaque nœud, son mot de passe restic et ses dépôts, pour que vous puissiez faire revenir un nœud ou restaurer ses sauvegardes avec restic seul.
