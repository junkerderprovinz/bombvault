# Gemeinsames Repository

Mehrere Server können in ein gemeinsames Repository kopieren. So heißt der Ordner, in dem die Sicherungen verschlüsselt liegen. Daten, die sie gemeinsam haben, liegen nur einmal dort, das spart Platz.

Ein Server, der Halter, verwaltet das Repository und räumt es auf. Die anderen können nur etwas hinzufügen.

## Bevor du dich entscheidest {#shared-limits}

!!! warning "Alle Mitglieder können alles lesen"
    Jeder Server in einem gemeinsamen Repository kann die Sicherungen der anderen öffnen. Entfernst du einen Server, könnte er den Schlüssel behalten haben. Sicher ausgesperrt ist er erst mit einem neuen gemeinsamen Repository.

- Der Halter kann die Sicherungen aller löschen.
- Ein Schaden am Repository trifft jeden Server, bewahre also woanders eine weitere Kopie auf.
- Es geht nur auf einem [Empfangsserver](receiver.md#receiving-server) und nur für Kopien.
- Vorhandene Sicherungen aus anderen Repositories ziehen nicht mit ein.

## Beim Halter einrichten {#shared-set-up}

Du brauchst eine [Gruppe](pairing.md), einen laufenden Empfangsserver und auf jedem Server eingeschaltetes **Sicherungen verschlüsseln**.

1. Klicke auf der Seite **Instanzen** auf **Gemeinsames Repository einrichten**.
2. Wähle einen **Ordner für das gemeinsame Repository** mit viel Platz. Lass Port 8001, außer er ist belegt.
3. Klicke auf **Einrichten und starten**. BombVault startet den Container `rest-server-shared` und testet ihn.

Danach hat das Repository eine eigene Karte unter **Gemeinsame Repositories**. Alles Weitere findest du dort hinter **Details**.

Soll auch der Halter dort sichern, öffne **Details**, geh in den Reiter **Mitglieder** und klicke auf **Auch hineinkopieren**. Schalte dann unter **Speicherorte** die Bereiche ein. Eine Kopie außer Haus ersetzt das nicht, denn das Repository liegt auf seinen eigenen Platten.

## Als Mitglied beitreten {#shared-join}

1. Öffne auf dem anderen Server **Speicherorte > Aus deiner Gruppe** und wähle **Gemeinsames Repository auf** mit dem Namen des Halters.
2. Die Karte beim Halter zeigt jetzt eine Anfrage. Öffne dort **Details** und klicke auf **Erlauben**. Ist der Beitritt nicht innerhalb eines Tages abgeschlossen, frage erneut.

    ![Das Fenster Gemeinsames Repository beim Halter, mit einer Beitrittsanfrage und dem Platz, den seine zwei Server sparen.](assets/screenshots/offsite/shared-repository-dark.png#only-dark)
    ![Das Fenster Gemeinsames Repository beim Halter, mit einer Beitrittsanfrage und dem Platz, den seine zwei Server sparen.](assets/screenshots/offsite/shared-repository-light.png#only-light)

3. Öffne beim Mitglied den neuen Speicherort **Shared with** mit dem Namen des Halters und schalte die Bereiche ein, die kopiert werden sollen.

Jeder Server erscheint im Repository unter seinem eigenen Namen. Zwei Server mit demselben `APP_KEY` können nicht beide beitreten.

## Aufräumen {#shared-upkeep}

Das macht nur der Halter. Er löscht dabei Daten, die keine Sicherung mehr braucht, was auch Prune heißt. Öffne dafür **Details** auf der Karte des Repositorys und geh in den Reiter **Aufräumen**. Dort findest du diese Einstellungen:

| Einstellung | Voreinstellung |
|---|---|
| **Aufräumfenster** | Sonntags um 03:00 |
| **Fensterlänge** | 6 h |
| **Ungenutzter Platz, den ein Prune lassen darf** | 5 % |
| **Nach dem Prune zurückgelesene Daten** | 5 % |
| **Wie lange aufheben** | Die Off-site-Regeln des Halters, außer du wählst **Eigene Regel festlegen** |

Die Mitglieder warten mit ihren Kopien, bis das Fenster zu ist. **Jetzt aufräumen** startet es sofort. Solange ein Mitglied eine offene [Anomalie](anomalies.md) hat, bleiben seine alten Sicherungen.

## Dein Platz darin {#shared-members}

Beim Mitglied steht das Repository auf der Seite **Instanzen** unter **Gemeinsame Repositories**, mit dem Namen des Halters. Die Karte zeigt, wie viele Server dabei sind und wann die letzte Kopie lief. **Details** nennt die anderen Server und sagt, wann als Nächstes aufgeräumt wird und wie viel Platz es spart.

## Wiederherstellen {#shared-restore}

Deine eigenen Sicherungen findest du im Reiter **Sicherungen** jedes Eintrags. Für die der anderen siehe [Andere Server](restore-other-server.md#other-servers).

## Austreten {#shared-leave}

Klicke beim Mitglied in **Details** auf **Austreten** oder beim Halter in **Details** im Reiter **Mitglieder** neben dem Server auf **Entfernen**. Die Sicherungen bleiben und werden weiter nach den Regeln des Halters aufgeräumt. **Sicherungen vergessen** unter **Ausgetretene Server** löscht sie alle.

## Aufgeben {#shared-give-up}

Öffne beim Halter **Details** auf der Karte des Repositorys. Klicke ganz unten auf **Aufgeben** und zur Bestätigung ein zweites Mal. BombVault entfernt den Container des gemeinsamen Repositorys und die Kopien, die dorthin gingen. Die Sicherungen bleiben im Ordner liegen. Lösch ihn selbst, wenn du sie nicht mehr brauchst.

Die Mitglieder erfahren davon und kopieren nicht mehr dorthin. Ist eines offline, hört es davon, sobald es wieder da ist. Solange noch eine Sicherung dorthin kopiert wird oder BombVault gerade aufräumt, kannst du das Repository nicht aufgeben. Versuch es danach noch einmal.

Danach kannst du ein neues gemeinsames Repository einrichten, auch in einem anderen Ordner. Die Mitglieder [treten ihm dann neu bei](#shared-join).

## Wenn ein Server verloren geht {#shared-emergency}

- **Ein Mitglied:** Starte den [Notfall-Assistenten](emergency.md) auf dem neuen Server. Er findet das Repository und die eigenen Sicherungen darin.
- **Der Halter:** Starte den Assistenten mit dem Kit des Halters. Kopple dann den neuen Server neu, richte seinen Empfangsserver ein und lege die Aufräumregeln wieder fest. Die Mitglieder prüfen, ob der neue Server das Repository wirklich hat, und kopieren danach von selbst dorthin.

Mit dem Kit des Halters übernimmt ein anderer Server das Repository. War das ein Versehen und der alte Halter läuft noch, klicke bei ihm in **Details** auf **Zurückholen**.
