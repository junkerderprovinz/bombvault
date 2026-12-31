# Deine Server in der App

Starte und prüfe Sicherungen vom Handy aus, zu Hause und unterwegs.

## Das Handy koppeln {#pairing}

1. Öffne auf einem Server **Einstellungen > Kopplung** und klicke auf **Phrase zeigen**, beim ersten Mal auf **Phrase generieren**. Neben den Wörtern erscheint ein QR-Code.
2. Öffne in der App **Einstellungen > Instanzen**, tippe auf **Instanz koppeln** und dann auf **QR-Code scannen**.
3. Klicke auf dem Server unter **Wartet auf Freigabe** auf **Freigeben**.

Das Handy bekommt alle Server der Gruppe. Betreibst du ein eigenes [Relay](pairing.md#relay), also einen Vermittlungsserver für unterwegs, nimm den QR-Code. Nur er enthält die Adresse des Relays. **Trennen** entfernt einen Server vom Handy.

## Benutzen {#switch}

Der Tab **Instanzen** zeigt einen Server mit seinen Aufträgen und letzten Läufen. Starte oder stoppe dort einen Auftrag, oder tippe auf den Namen, um den Server zu wechseln. **Ganze Oberfläche öffnen** zeigt die Seiten des Servers selbst, schon angemeldet.

Unterwegs läuft das über das Relay.

## Was ein Handy darf {#sign-in}

| In der App, ohne Passwort | Nur im Browser: Adresse des Servers öffnen und mit dem Passwort anmelden |
|---|---|
| Alles ansehen | Einstellungen und Speicherorte ändern |
| Sicherungen starten und abbrechen | Sicherungen löschen |
| Wiederherstellen, mit vorheriger Sicherung des jetzigen Stands | Schlüssel und Recovery-Kit |
| Einen Eintrag in den Zeitplan nehmen oder herausnehmen | Einträge hinzufügen, [Knoten](nodes.md) verwalten (andere BombVaults, die dieser Server plant) |
| [Anomalien](anomalies.md) quittieren, also Warnungen zu auffälligen Sicherungen schließen | Dateien speichern, außer Datenbank-Dumps |

- Wiederherstellen in einen Ordner landet im Wiederherstellungsordner des Servers.
- Quittierst du eine Anomalie auf dem Handy, löscht BombVault die alten Sicherungen des Eintrags weiter nicht. Das endet erst, wenn du im Browser auf der Seite **Anomalien** auf **Alte Sicherungen nicht mehr zurückhalten** klickst.
- Über das Relay lassen sich keine Dateien speichern.

## Das Handy vom Server aus planen {#phone-plan}

Ein Server kann einstellen, wann dein Handy [sich selbst sichert](android.md#phone) und was mitkommt. Das Handy muss dem erst zustimmen.

1. Öffne in der App **Einstellungen > Instanzen** und schalte unter dem Server **Darf Zeitplan und Auswahl ändern** ein.
2. Öffne auf diesem Server **Instanzen** und klicke auf der Karte des Handys auf **Zeitplan und Auswahl**.
3. Ändere, was du möchtest, und klicke auf **Speichern**.

Das Handy holt sich die Änderung, sobald du seine App öffnest. Es sieht außerdem nach jeder Sicherung nach und etwa jede Stunde, solange es im WLAN am Ladegerät hängt. Bis dahin sichert es wie bisher, und du kannst auf **Zurücknehmen** klicken. Danach steht im Fenster, ob das Handy die Änderung übernommen hat, und wenn nicht, warum. Auch am Handy sagt dir eine leise Benachrichtigung Bescheid.

| Ein Server, dem du das erlaubt hast, kann | Er kann nie |
|---|---|
| Deine App-Liste, deine Ordner und die Namen deiner Pläne sehen | Passwörter und Schlüssel sehen oder ändern |
| Ändern, wann eine Sicherung läuft und unter welchen Bedingungen: Laden, WLAN, Akkustand | Ändern, wohin Sicherungen gehen oder wie viele bleiben |
| Apps, Ordner, SMS, Anrufliste, Kontakte, Kalender und WLAN-Netze auswählen | Sicherungen löschen oder wiederherstellen oder der App Rechte geben |

- Änderst du etwas am Handy, nachdem du das Fenster am Server geöffnet hast, gilt das Handy. Deine ganze Änderung vom Server fällt dann weg, und du machst sie noch einmal.
- Wählst du etwas aus, das BombVault am Handy noch nicht lesen darf, zum Beispiel SMS, wartet nur dieser Teil. In der Übersicht der App steht dann, was fehlt, mit einem Knopf **Erlauben**.
- Schaltest du den Schalter aus, kann der Server ab sofort nichts mehr ändern, und eine wartende Änderung verfällt. Dasselbe passiert, wenn du den Server trennst.

## Ein verlorenes Handy {#instances}

Klicke auf der Seite **Instanzen** jedes Servers auf der Karte des Handys auf **Entfernen**. Das Handy kennt die zwölf Wörter aber noch. So sperrst du es endgültig aus:

1. Klicke auf jedem Server unter **Einstellungen > Kopplung** auf **Gruppe verlassen**.
2. [Koppele die Server neu](pairing.md#pairing). Dabei entstehen neue Wörter.

## Ein Zertifikat oder Schlüssel hat sich geändert {#certificates}

Die App merkt sich Zertifikat und Schlüssel jedes Servers. Ändert sich eines davon, warnt sie dich. Vertraue dem neuen nur, wenn du den Grund kennst, etwa nach einer Neuinstallation.

Weist ein Server dein Handy ab, öffne ihn im Browser, wähle auf der Karte des Handys **Schlüssel vergessen**, bestätige und öffne die App neu. Passiert es ein zweites Mal, hat jemand anderes deine zwölf Wörter. Dann koppele alles neu mit neuen Wörtern.

## Ohne die App {#browser}

In Chrome oder Edge kannst du die Weboberfläche von BombVault als App installieren.
