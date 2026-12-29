# Weitere Apps der Gruppe

Deine BombVault-Server und Handys bilden eine [Gruppe](pairing.md). Hinein kommt man mit zwölf geheimen Wörtern, der Phrase. Auch ShipLog, TowerTorch, FireSquire und TollRoll können beitreten.

## Eine App verbinden {#fortress}

1. Öffne in BombVault **Einstellungen > Kopplung** und klicke auf **Phrase zeigen**, beim ersten Mal auf **Phrase generieren**. Gib die Wörter in der anderen App ein oder scanne den QR-Code.
2. Hat die andere App schon eine Gruppe und BombVault noch keine, klicke stattdessen in BombVault auf **Phrase eingeben**.
3. Die App steht jetzt auf der Seite **Instanzen** unter **Weitere Apps der Gruppe**. Dort kannst du sie öffnen oder mit **Herausnehmen** aus der Gruppe nehmen.

Unter **Einstellungen > Kopplung** hat **Berechtigungen** einen Schalter für alles, was eine App darf. Anfangs sind alle an, außer dem zum [Zurückgeben](#app-backup), den nur die andere App einschalten kann.

| App | Was sie mit BombVault macht |
|---|---|
| **ShipLog** | Bittet um eine Sicherung, bevor sie einen Container aktualisiert. BombVault überlässt ihr das Aktualisieren dieser Container, deshalb bleibt **Nach erfolgreicher Sicherung aktualisieren** bei ihnen aus. |
| **TowerTorch** | Bittet vor einem Wartungslauf um eine Sicherung. |
| **FireSquire** | Prüft, wann das Flash-Laufwerk gesichert wurde. |
| **TollRoll** | Zeigt BombVault auf dem Unraid-Dashboard. |

## Die eigene Sicherung der App {#app-backup}

Bevor BombVault den Container so einer App sichert, holt es auch die Sicherung, die die App von sich selbst macht. Das geht nur, solange deine Sicherungen [verschlüsselt](encryption.md) sind, wie von Haus aus.

So gibst du sie zurück, etwa an ShipLog:

1. Schalte in ShipLog die Berechtigung ein, mit der BombVault der App ihre Sicherungen zurückgeben darf. In BombVault kannst du sie nur wieder ausschalten.
2. Öffne in BombVault den Container unter **Sicherungen** und klicke im Menü der Sicherung auf **An ShipLog zurückgeben**. Das ersetzt, was die App gerade hat. Fragt die App danach nach einem Passwort, gib das ein, mit dem die Sicherung gemacht wurde.

## Die Phrase ändern {#change}

**Ändern** erzeugt neue Wörter und sagt jedem Gerät Bescheid. Die alten gelten noch 30 Tage. Die Seite **Kopplung** nennt die Geräte, die die neuen nicht bekommen haben.
