# Deine Server in der App

Starte und prüfe Sicherungen vom Handy aus, zu Hause und unterwegs.

## Das Handy koppeln {#pairing}

1. Öffne auf einem Server **Einstellungen > Kopplung** und klicke auf **Phrase zeigen**. Neben den Wörtern erscheint ein QR-Code.
2. Öffne in der App **Einstellungen > Instanzen**, tippe auf **Instanz koppeln** und dann auf **QR-Code scannen**.
3. Klicke auf dem Server unter **Wartet auf Freigabe** auf **Freigeben**.

Das Handy bekommt alle Server der Gruppe. Nutzt du ein Relay unter **Selbst gehostet**, nimm den QR-Code, denn nur er enthält die Adresse des Relays. **Trennen** entfernt einen Server vom Handy.

## Benutzen {#switch}

Der Tab **Instanzen** zeigt einen Server mit seinen Aufträgen und letzten Läufen. Starte oder stoppe dort einen Auftrag, oder tippe auf den Namen, um den Server zu wechseln. **Ganze Oberfläche öffnen** zeigt die Seiten des Servers selbst, schon angemeldet.

Unterwegs läuft das über das [Relay](pairing.md#relay).

## Was ein Handy darf {#sign-in}

| Ohne Passwort | Braucht das Passwort unter der Adresse des Servers |
|---|---|
| Alles ansehen | Einstellungen und Speicherorte ändern |
| Sicherungen starten und abbrechen | Sicherungen löschen |
| Wiederherstellen, mit vorheriger Sicherung des jetzigen Stands | Schlüssel und Recovery-Kit |
| Einen Eintrag in den Zeitplan nehmen oder herausnehmen | Einträge hinzufügen, [Knoten](nodes.md) verwalten |
| Anomalien quittieren | Dateien speichern, außer Datenbank-Dumps |

- Wiederherstellen in einen Ordner landet im Wiederherstellungsordner des Servers.
- Quittierst du auf dem Handy eine Anomalie, bleiben die alten Sicherungen, bis jemand am Server auf **Alte Sicherungen nicht mehr zurückhalten** klickt.
- Über das Relay lassen sich keine Dateien speichern.

## Ein verlorenes Handy {#instances}

Klicke auf der Seite **Instanzen** jedes Servers auf der Karte des Handys auf **Entfernen**. Das Handy kennt die zwölf Wörter noch, also klicke zum endgültigen Aussperren auf jedem Server auf **Gruppe verlassen** und koppele die Server mit neuen Wörtern neu.

## Ein Zertifikat oder Schlüssel hat sich geändert {#certificates}

Die App merkt sich Zertifikat und Schlüssel jedes Servers. Ändert sich eines davon, warnt sie dich. Vertraue dem neuen nur, wenn du den Grund kennst, etwa nach einer Neuinstallation.

Weist ein Server dein Handy ab, öffne ihn im Browser, wähle auf der Karte des Handys **Schlüssel vergessen**, bestätige und öffne die App neu. Passiert es ein zweites Mal, hat jemand anderes deine zwölf Wörter. Dann koppele alles neu mit neuen Wörtern.

## Ohne die App {#browser}

In Chrome oder Edge kannst du die Weboberfläche von BombVault als App installieren.
