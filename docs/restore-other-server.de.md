# Von einem anderen Server wiederherstellen

## Aus einem alten Sicherungsordner {#old-backup-folder}

Öffnet die Sicherungen eines BombVault, das nicht mehr läuft. Deine Einstellungen und Sicherungen bleiben, wie sie sind, und in den alten Ordner wird nichts geschrieben.

1. Öffne **Wiederherstellung > Andere Quellen > Aus einem alten Sicherungsordner**.
2. Wähle den Ordner oder tippe die Adresse ein.
3. Gib das Anmeldepasswort des alten Servers ein, oder ziehe die Datei seines [Recovery-Kits](recovery-kit.md) in das Feld **Recovery-Kit auswählen**.
4. Wähle einen Snapshot und stelle ihn wieder her.

So liest du auch Ordner, die du beim Verschieben oder Entfernen eines Speicherorts zurückgelassen hast.

Um einen ganzen Server zu ersetzen, nimm den [Notfall-Assistenten](emergency.md).

## Ein Container braucht ein anderes Netzwerk {#network}

Gibt es das Netzwerk des Containers hier nicht, wähle unter seiner Zeile ein anderes. Seine feste IP und MAC-Adresse fallen dann weg.

## Geholte Sicherungen {#fetched}

Sicherungen, die dieser Server [geholt](receiver.md#fetcher) hat, findest du unter **Andere Quellen** als **Geholt von** mit dem Namen des Servers. Du brauchst kein Passwort. Ordner und Datasets landen in einem Ordner deiner Wahl. Container und VMs kommen nur als Dateien zurück.

## Andere Server {#other-servers}

Nutzt du ein [gemeinsames Repository](shared-repository.md), stehen seine Mitglieder unter **Andere Server**. Klicke auf eines, um seine Sicherungen zu sehen. Container und VMs kommen nur als Dateien zurück.

## Knoten {#nodes}

Ein Knoten ist ein anderes BombVault, dessen Sicherungen dieser Server plant. Klicke unter **Sicherungen** im Abschnitt des Knotens auf den Eintrag und stelle ihn auf seiner Seite wieder her. Siehe [Knoten](nodes.md#entries). Ist der Knoten selbst weg, richte ihn mit [Neu verbinden](nodes.md#replace-release) wieder ein.
