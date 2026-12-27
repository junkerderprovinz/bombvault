# Weitere Apps der Gruppe

ShipLog, TowerTorch, FireSquire und TollRoll können mit denselben zwölf Wörtern in die Gruppe von BombVault kommen.

## Eine App verbinden {#fortress}

1. Öffne in BombVault **Einstellungen > Kopplung** und klicke auf **Phrase zeigen**. Gib die Wörter in der anderen App ein oder scanne den QR-Code.
2. Hat die andere App schon eine Gruppe und BombVault noch keine, klicke stattdessen in BombVault auf **Phrase eingeben**.
3. Schalte **Weitere Apps der Gruppe** ein.

Unter **Berechtigungen** gibt es für alles, was eine App darf, einen Schalter. Alle sind anfangs an.

| App | Was sie mit BombVault macht |
|---|---|
| **ShipLog** | Bittet um eine Sicherung, bevor sie einen Container aktualisiert. BombVault überlässt ihr das Aktualisieren dieser Container, deshalb bleibt **Nach erfolgreicher Sicherung aktualisieren** bei ihnen aus. |
| **TowerTorch** | Bittet vor einem Wartungslauf um eine Sicherung. |
| **FireSquire** | Prüft, wann das Flash-Laufwerk gesichert wurde. |
| **TollRoll** | Zeigt BombVault auf dem Unraid-Dashboard. |

## Die eigene Sicherung der App {#app-backup}

Bevor BombVault den Container so einer App sichert, holt es auch die eigene Sicherung der App. Dafür braucht es ein verschlüsseltes Repository. Du findest sie in der Liste der Sicherungen des Containers.

Um eine zurückzugeben, schalte **Sicherungen an Apps zurückgeben** ein und nimm **An … zurückgeben**. Das ersetzt, was die App gerade hat.

## Die Phrase ändern {#change}

**Ändern** erzeugt neue Wörter und sagt jedem Gerät Bescheid. Die alten gelten noch 30 Tage. Die Seite **Kopplung** nennt die Geräte, die die neuen nicht bekommen haben.
