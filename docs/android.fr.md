# Application Android

L'application Android fait deux choses, et vous pouvez utiliser l'une, l'autre ou les deux. Elle sauvegarde le téléphone lui-même, avec ses applis et ses dossiers, et elle pilote les instances BombVault de votre groupe. À la première ouverture, elle vous demande si vous voulez **Sauvegarder ce téléphone**, **Piloter une instance** ou les deux. Vous pourrez ajouter l'autre plus tard dans les réglages.

En bas se trouvent les onglets **Aperçu**, **Sauvegarder**, **Restaurer**, **Historique** et **Instances**. L'aperçu montre la dernière sauvegarde et la prochaine, l'état de vos instances et, sous **À toi de jouer**, ce qui reste à faire, par exemple une clé de récupération que vous n'avez pas encore notée.

## Obtenir l'application {#install}

- **Paramètres, Applications :** la carte de l'application Android propose l'APK de la version que votre serveur exécute, avec un code QR à scanner depuis le téléphone, et renvoie vers la fiche F-Droid.
- **APK :** chaque version publie `bombvault-android.apk` sur sa page de release, et [ce lien](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) télécharge toujours la dernière version. Elle nécessite Android 10 ou ultérieur, et Android demande une fois si l'application avec laquelle vous ouvrez le fichier a le droit d'installer des applications.
- **Google Play :** [BombVault sur Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Elle est signée avec la même clé que l'APK, l'une s'installe donc par-dessus l'autre.
- **F-Droid :** [BombVault sur F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid compile lui-même l'application à partir du code source et la signe avec sa propre clé, une nouvelle version y arrive donc quelques jours plus tard. Pour passer de l'application F-Droid à l'APK ou inversement, désinstallez d'abord l'autre.

Appairez l'application avec des serveurs en version 9.7.0 ou ultérieure. Un serveur d'une version plus ancienne peut faire partie du même groupe, mais il affiche le téléphone comme une simple instance.

## BombVault sur le téléphone {#phone}

BombVault tourne sur le téléphone lui-même et n'a pas besoin de serveur pour cela. Il faut un téléphone ARM 64 bits. restic et rclone sont fournis avec l'application, et chaque sauvegarde est chiffrée.

Tant que BombVault tourne, vous voyez une notification qui empêche Android de l'arrêter. Après un redémarrage du téléphone, il repart tout seul. Android demande une fois si l'application peut envoyer des notifications.

### Lieu de stockage {#storage}

Vous le choisissez dans **Réglages, Lieu de stockage** :

- **Sur ce téléphone :** un dossier dans la mémoire du téléphone, sur une carte SD ou sur une clé USB.
- **Sur le réseau :** SMB, SFTP ou WebDAV.
- **Dans le cloud :** Google Drive, OneDrive, Dropbox et d'autres avec une connexion dans le navigateur, des services comme MEGA et Proton Drive avec vos identifiants, d'autres avec une clé API ou un jeton de votre compte, et Nextcloud, ownCloud, OpenCloud, OxiCloud ou Seafile sur votre propre serveur. Si votre compte utilise la double authentification, vous pouvez aussi saisir le code pour MEGA, Proton Drive, iCloud Drive et Internxt.
- **Stockage objet :** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift et bien d'autres, avec **S3 personnalisé** pour tout autre service qui fonctionne comme S3.

BombVault essaie la connexion avant d'enregistrer quoi que ce soit, si bien qu'une mauvaise adresse ou un mauvais mot de passe se voit tout de suite. Quand la place vient à manquer, l'aperçu le signale et **Faire de la place** liste les sauvegardes que vous pouvez supprimer. Les sauvegardes protégées et la plus récente restent toujours.

### Applis, dossiers et plans {#plans}

Sous **Sauvegarder**, vous choisissez les applis et les dossiers, et ce que vous voulez inclure d'autre du téléphone : les réseaux Wi-Fi enregistrés, les SMS, le journal d'appels et les contacts. Le plan principal sauvegarde tout selon l'horaire que vous définissez. Si vous le souhaitez, il attend le Wi-Fi, le chargeur ou une batterie assez chargée. Vous pouvez ajouter vos propres plans pour des applis, des dossiers ou le téléphone, et un plan qui supprime les sauvegardes des applis désinstallées depuis longtemps. La tuile **Sauvegarder maintenant** des réglages rapides lance une sauvegarde sans ouvrir l'application.

Avec root, les autorisations de chaque appli sont sauvegardées aussi. Touchez une appli dans la liste pour laisser les siennes de côté. Les applis fournies avec le téléphone ne sont pas sauvegardées. BombVault se laisse aussi de côté, ses réglages rejoignent la sauvegarde d'eux-mêmes.

Les SMS, le journal d'appels et les contacts demandent aussi root, car l'appli ne demande aucune de ces autorisations à Android. Les SMS reçus et envoyés sont sauvegardés, mais pas les images ni les autres pièces jointes. Les contacts liés à un compte, comme Google, reviennent avec sa synchronisation, BombVault ne prend donc que ceux qui existent uniquement sur le téléphone. Les groupes de contacts ne sont pas repris.

Les trois dernières sauvegardes de chaque appli et toutes les sauvegardes d'un dossier sont conservées jusqu'à ce que vous choisissiez votre propre nombre dans le plan. Dans **Historique**, vous pouvez écrire une note sur une sauvegarde et la protéger. Une sauvegarde protégée reste, quel que soit le nombre.

Quand une sauvegarde échoue ou prend du retard, BombVault vous prévient par une notification. Vous pouvez désactiver chaque type de notification dans les réglages de l'appli, sous Apparence. Si vos sauvegardes vont sur une clé ou une carte qui n'est pas branchée, une sauvegarde prévue attend et démarre dans la minute une fois que vous l'avez branchée.

Avec root, BombVault arrête une appli pendant qu'il lit ses données, pour que rien ne change en cours de route. À partir d'Android 13, l'appli garde ses alarmes et ses tâches planifiées. Sur les versions plus anciennes, Android les retient jusqu'à ce que vous rouvriez l'appli, alors ouvrez-y une fois votre messagerie et votre réveil après une sauvegarde.

### Accès {#access}

**Réglages, Accès** montre ce que BombVault peut faire sur le téléphone :

- **Tous les fichiers :** sans cet accès, BombVault ne voit pas vos dossiers. Android ouvre la page où vous l'accordez.
- **Root :** Android ne laisse aucune appli lire les données d'une autre, donc sans root seules les applis elles-mêmes sont sauvegardées. Avec root s'y ajoutent leurs réglages, leurs comptes et leurs parties, ainsi que les réseaux Wi-Fi, les SMS, le journal d'appels et les contacts. Votre gestionnaire root vous demande une fois, et la même page permet de désactiver root. Certains gestionnaires root, comme APatch et KernelSU, ne demandent rien. Autorisez d'abord BombVault dans leur liste d'applis.
- **Shizuku :** installe les applis restaurées sans root et sans vous demander pour chacune. Vous le lancez vous-même après chaque redémarrage du téléphone. L'appli liste les éditions au choix et ouvre celle que vous choisissez. La dernière version de [Shizuku](https://shizuku.rikka.app/download/) lui-même date de mai 2025. Les forks encore maintenus, comme [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) et [celui de HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), fonctionnent aussi et conviennent mieux aux versions récentes d'Android.
- **Optimisation de la batterie :** désactivez-la pour BombVault, sinon Android risque d'arrêter une sauvegarde la nuit.
- **Règles d'arrière-plan du téléphone :** les téléphones Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung et Asus ont leurs propres règles pour les applis en arrière-plan. Le bouton vous y emmène. Autorisez BombVault, sinon une sauvegarde planifiée pourrait ne pas démarrer.

### Clé de récupération {#key}

La clé se compose de douze mots. Écrivez-les sur papier sous **Réglages, Clé de récupération** et gardez la feuille en lieu sûr. Sans eux, personne ne peut ouvrir la sauvegarde une fois le téléphone perdu, pas même vous. Avant de cocher ce point, l'appli vous demande trois des mots.

### Restaurer {#restore}

Sous **Restaurer**, vous choisissez une sauvegarde et récupérez tout, toutes les applis, tous les dossiers ou des éléments isolés. Vous décidez quelles parties d'une appli reviennent et si elles vont à leur place d'origine ou dans un dossier de votre choix. Sans root, Android vous interroge pour chaque appli qu'il installe, sauf si Shizuku tourne.

Les données d'une appli reviennent exactement telles qu'elles ont été sauvegardées, et ce que l'appli a enregistré depuis est perdu. Les fichiers des dossiers partagés d'une appli, comme les images d'une messagerie, restent. Les réseaux Wi-Fi reviennent à partir d'Android 11. Les SMS, les appels et les contacts s'ajoutent à ce qui se trouve sur le téléphone, et rien n'apparaît en double.

Si une appli ne fonctionne pas sur ce téléphone, BombVault le dit avant que vous commenciez. Quand vous réinstallez une appli qui a encore des données dans une sauvegarde, une notification propose de les récupérer. Il faut root pour cela.

Avec root, vous pouvez aussi reprendre l'identifiant d'appareil des applis. Le téléphone redémarre alors une fois à la fin.

### Passer à un nouveau téléphone {#move}

Installez l'application sur le nouveau téléphone et touchez **Reprendre un ancien téléphone**. Insérez la carte SD ou la clé USB, ou connectez-vous à l'endroit où se trouve la sauvegarde. Saisissez ensuite les douze mots de l'ancien téléphone. BombVault montre ce qu'il a trouvé, et vous reprenez tout ou une sélection, avec vos plans et vos réglages.

## Appairage par code QR {#pairing}

1. Sur n'importe quel serveur de votre groupe, ouvrez **Paramètres, Appairage** et choisissez **Afficher la phrase**. Les douze mots apparaissent avec un code QR à côté.
2. Dans l'application, ouvrez **Réglages, Instances** et touchez **Appairer une instance**. Touchez **Scanner un code QR** et pointez le téléphone vers le code, ou collez ou saisissez les mots. À la première ouverture du scanner, Android demande l'accès à l'appareil photo.
3. Le téléphone attend ensuite dans la carte **En attente d'approbation** sous **Paramètres, Appairage** sur les serveurs du groupe. Appuyez sur **Approuver** sur l'un d'eux. Les mots seuls ne font entrer aucun nouvel appareil, voir [Appairage des instances](offsite-recovery.md#pairing).

Le téléphone rejoint le groupe comme une instance de plus et reçoit tous ses serveurs. Il lit ce qui tourne sur chaque serveur via le groupe, sans connexion, directement à la maison et via le relais à l'extérieur. Le fonctionnement du groupe lui-même est décrit sous [Appairage des instances](offsite-recovery.md#pairing).

L'application rejoint le groupe via son relais, même à la maison. Si le relais de vos instances est réglé sur **Auto-hébergé**, scannez le code : il contient l'adresse du relais, ce que les douze mots seuls ne font pas. Avec **Cette instance**, le téléphone suit vos instances sur ce relais et passe par **ParleyPort** tant que ce relais ne répond pas.

**Dissocier**, à côté d'une instance, la retire du téléphone. Quand vous retirez la dernière, le téléphone quitte le groupe.

## Hors de chez soi {#away}

L'application essaie d'abord un serveur à sa propre adresse. Quand celle-ci ne répond pas, par exemple sur le réseau mobile, elle ouvre l'interface du serveur via le relais du groupe. Un serveur du groupe dont l'application ne connaît pas encore l'adresse s'ouvre de la même façon. Si ni l'adresse ni le relais ne répondent, l'onglet **Instances** l'affiche comme **Inaccessible**.

Via le relais, la page atteint ce qu'un téléphone appairé atteint à la maison, comme décrit plus bas. La connexion avec le mot de passe et l'enregistrement de fichiers ne fonctionnent qu'à l'adresse propre du serveur. Les barres de progression se mettent à jour toutes les deux secondes au lieu de façon continue. Les fichiers de l'interface restent sur le téléphone après la première visite, donc les visites suivantes se chargent plus vite. Un serveur antérieur à 10.0.0 ne s'ouvre qu'à sa propre adresse.

L'application n'accepte une réponse que si le serveur l'a signée avec la clé que l'application a épinglée lors de son premier contact avec ce serveur. Si le serveur répond plus tard avec une autre clé, l'application vous montre l'empreinte de la nouvelle clé, et la page ne s'ouvre qu'après que vous l'avez approuvée.

## Changer d'instance {#switch}

L'onglet **Instances** montre une instance à la fois, avec ses tâches, ses dernières exécutions et son état, **Connecté** ou **Inaccessible**. Vous pouvez y lancer une tâche ou annuler celle qui tourne. Si vous avez plusieurs instances, touchez le nom en haut pour en changer.

Touchez **Ouvrir l'interface complète** et les pages de l'instance s'ouvrent dans une fenêtre, directement à la maison et sinon via le relais. La flèche de retour à côté du nom de l'instance la ferme.

## Connecté d'office sur un téléphone appairé {#sign-in}

Un téléphone appairé à votre groupe ouvre chacun de ses serveurs avec la session déjà ouverte. Avant de charger une page, il demande une session à ce serveur via le groupe, et un serveur n'en accorde qu'à un membre qui est un téléphone.

Un téléphone appairé n'obtient pas tout ce qu'un mot de passe donne. Sa session atteint une liste fixe de ce que montre l'application : l'aperçu, les exécutions et le journal d'activité, les sauvegardes à consulter, à lancer, à vérifier et à restaurer, les anomalies, la recherche de mises à jour et la page Instances à consulter, sans les dépôts reçus ni les sources de rapatriement de ses membres. Sur les pages des sauvegardes et des éléments, il peut aussi ajouter un élément à la planification ou l'en retirer, le refuser, étiqueter une sauvegarde, retirer les instantanés restants d'une arborescence ZFS et chercher des éléments dans le stockage des sauvegardes. L'ajout d'un élément reste réservé à l'interface web, car le nouvel élément se choisit parmi les dossiers du serveur. Les destinations, les serveurs ZFS et les commandes lui parviennent sans leurs adresses, leurs identifiants ni leurs secrets.

Une restauration qui remplace l'original sauvegarde d'abord l'état actuel : un conteneur, une VM, un jeu de dossiers, une stack Compose entière avec son dossier de projet, un plugin de la flash (la flash est sauvegardée) et un dump de base de données importé dans la base en service (le conteneur est sauvegardé). Si cette sauvegarde échoue, rien n'est remplacé. Une restauration dans un dossier, comme un dump de base de données enregistré dans un dossier, va dans un nouveau dossier à l'intérieur du dossier de restauration défini sous **Paramètres, Restauration**, et la fenêtre n'en propose aucun autre.

Sous **Autres sources**, **Depuis un ancien dossier de sauvegarde** ouvre le dépôt d'une autre instance avec sa clé ou son kit de récupération. Un dépôt sur le réseau s'ouvre avec les identifiants que vous saisissez, qui ne servent que pour cette session et ne sont jamais renvoyés. Un dossier sur le serveur ne s'ouvre que depuis le dossier de restauration, et chaque élément revient sous forme de fichiers dans un nouveau dossier à cet endroit : un conteneur ou une VM n'est pas recréé depuis le téléphone. **Importer depuis le plugin Appdata.Backup** et **Tâches de Duplicati, Duplicacy ou Borg** demandent une connexion sur le serveur lui-même, car ils lisent des dossiers n'importe où sur le serveur ou créent des destinations et des identifiants.

Une anomalie acquittée ou marquée comme attendue sur le téléphone garde les anciennes sauvegardes qu'elle retient jusqu'à ce que quelqu'un se connecte avec le mot de passe et choisisse **Ne plus conserver les anciennes sauvegardes** parmi les constats fermés. Les clés, le kit de récupération, les copies déposées, les paramètres et la suppression de sauvegardes restent liés à une connexion sur le serveur lui-même, et tout le reste répond qu'il faut cette connexion. Via le relais, la même liste s'applique, aussi sur un serveur sans mot de passe.

Chaque téléphone que le groupe a laissé entrer se connecte tout seul, et aucun réglage ne le commande. Une réinitialisation du mot de passe déconnecte tous les téléphones, puis les téléphones se reconnectent tout seuls. Pour tenir un téléphone à l'écart, supprimez-le sur la page Instances.

## Certificats {#certificates}

Un certificat auto-signé est approuvé une fois, par son empreinte SHA-256. L'application vous le demande la première fois que vous ouvrez l'interface complète du serveur. Si le serveur en présente plus tard un autre, l'application vous avertit et ne l'ouvre qu'après que vous avez approuvé le nouveau certificat.

## Le téléphone sur la page Instances {#instances}

Le téléphone obtient sa propre carte sur la page Instances de chaque serveur du groupe, marquée comme application Android et portant le nom que le téléphone a dans les réglages d'Android. Elle n'a pas de fiche de protection, puisque le téléphone garde ses propres sauvegardes pour lui. **Supprimer** la retire de la page et met fin à sa session sur-le-champ, tout comme la désactivation de **Interroger cette instance** sous **Surveillance** dans ses détails. **Supprimer** retire aussi l'accès que le téléphone a reçu pour le serveur récepteur de ce serveur. Ses sauvegardes y restent, et dès que vous réactivez le téléphone, il peut se connecter au serveur récepteur depuis son aperçu. Un téléphone simplement désactivé garde cet accès. Le téléphone connaît toujours les mots, il réapparaît donc quand son application s'ouvre, mais désactivé, et il n'obtient aucune session tant que personne ne l'active. Pour un téléphone perdu, supprimez sa carte sur chaque serveur, ou faites **Quitter le groupe** sur chaque instance et appairez-les de nouveau avec de nouveaux mots. Quitter le groupe retire aussi l'accès de tous ses téléphones aux serveurs récepteurs.

Un téléphone appairé avant la version 10.0.0 commence à signer ses appels lors de sa première visite après la mise à jour, et chaque serveur garde la première clé qu'il reçoit pour ce téléphone. Si quelqu'un d'autre qui connaît les mots du groupe arrive le premier pendant que le téléphone est hors ligne, ce serveur refuse alors le téléphone, et l'application ne peut plus l'ouvrir via le relais. Pour y remédier, connectez-vous à ce serveur dans un navigateur, choisissez **Oublier la clé** sur la carte du téléphone dans la page Instances, puis **Confirmer l'oubli**, et rouvrez l'application. Le serveur prend la clé propre du téléphone à son prochain appel. Si le téléphone est de nouveau refusé, quelqu'un d'autre a les mots : faites **Quitter le groupe** sur chaque instance et appairez-les de nouveau avec de nouveaux mots, comme pour un téléphone perdu.

## Nœuds {#nodes}

Les [nœuds](nodes.md) se gèrent dans l'interface web. La session d'un téléphone appairé ne les atteint pas, l'application n'affiche donc aucune carte de nœud sur la page Instances, aucune carte **Nœuds** dans l'aperçu et aucune section de nœud sous **Sauvegardes**, et **Afficher la phrase** dans la fenêtre **Ajouter** répond qu'il faut une connexion sur le serveur lui-même. Ouvrez le serveur dans un navigateur et connectez-vous avec le mot de passe pour ajouter un nœud, changer la destination de ses sauvegardes ou restaurer l'un de ses éléments.

## Paramètres {#settings}

La roue dentée ouvre les réglages de l'application. En plus du lieu de stockage, de l'horaire, de la clé de récupération, de l'accès et des instances, vous y trouvez :

- **Apparence :** clair ou sombre, couleurs, coins, libellés, animations et plus encore. L'apparence ne concerne que ce téléphone et laisse vos instances telles quelles. Vous y retrouvez aussi les avis que vous avez fermés.
- **Verrouillage de l'appli :** demande le verrouillage de l'écran à l'ouverture de l'application, par empreinte ou visage si vous le souhaitez, et de nouveau après le délai que vous choisissez.
- **Tuile « Sauvegarder maintenant » :** ajoute la tuile aux réglages rapides.
- **Sauvegarde des réglages :** enregistre vos instances et les réglages de l'application dans un fichier et les récupère. Avec un mot de passe, tout le fichier est chiffré et peut contenir vos identifiants. Avant de remplacer quoi que ce soit, l'application montre ce que contient le fichier. La carte **Sauvegardes automatiques** écrit toute seule un tel fichier tous les quelques jours et en garde autant que vous le voulez.
- **Infos :** la version, **Nouveautés**, les composants et un **Rapport de bug** à enregistrer sous forme de fichier ZIP en cas de problème. Il ne contient ni mot de passe, ni clé, ni phrase.

L'application parle la langue de votre téléphone.

## Téléchargements et envois {#files}

La session d'un téléphone appairé enregistre un seul type de fichier : un dump de base de données se télécharge dans le dossier Téléchargements du téléphone quand l'application ouvre le serveur à sa propre adresse. Pour tout le reste, connectez-vous d'abord avec le mot de passe à l'adresse propre du serveur. Après cette connexion, les exports, les kits de récupération et les ZIP de la flash arrivent dans le dossier Téléchargements du téléphone, comme depuis un navigateur, et un import de paramètres ouvre le sélecteur de fichiers du téléphone. Via le relais, aucun fichier n'est enregistré.

## Sur un écran tactile {#touch}

Rien ne se survole avec un doigt, un contrôle s'assombrit donc tant qu'il est maintenu, et un bouton portant le logo d'une marque s'allume dans la couleur de cette marque jusqu'à ce que le doigt se lève. Un appui long sur un bouton compte comme un toucher lent et n'ouvre aucun menu de lien. Toucher un bouton grisé affiche la raison pour laquelle il est grisé, jusqu'à ce que vous touchiez ailleurs.

## Ou dans un navigateur {#browser}

Chrome et Edge peuvent installer l'interface web de BombVault comme une application dans sa propre fenêtre, sur un téléphone comme sur un ordinateur. Rien n'est mis en cache, une mise à jour apparaît donc immédiatement.

## Confidentialité {#privacy}

L'application n'a ni comptes, ni publicité, ni statistiques d'utilisation. Elle ne tourne en arrière-plan que pour sauvegarder le téléphone, si vous l'avez demandé. Sa [politique de confidentialité](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) indique ce qu'elle stocke et ce qu'elle envoie, et à qui.
