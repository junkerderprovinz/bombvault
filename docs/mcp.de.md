# MCP-Server

Ein KI-Assistent wie Claude Code kann lesen, wie es um deine Sicherungen steht. Wenn du es erlaubst, kann er auch eine starten. Der Server ist aus, bis du einen Schlüssel anlegst.

## Einen Assistenten verbinden {#switch-on}

1. Öffne **Einstellungen > Anbindungen > Verbundene Clients** und klicke auf **Client wählen**.
2. Wähle deinen Assistenten. Steht er nicht in der Liste, nimm **Anderer Client**.
3. Übernimm die Vorauswahl **Neuer Schlüssel** und den vorgeschlagenen Namen. Nimm pro Assistent einen Schlüssel, dann kannst du jeden einzeln widerrufen.
4. Schalte **Sicherungen starten erlauben** ein, wenn er welche starten soll. Sonst kann er nur lesen.
5. Klicke auf **Schlüssel anlegen** und kopiere ihn. Er erscheint nur einmal.
6. Folge den Schritten im Fenster. Es wird grün, wenn sich der Assistent zum ersten Mal meldet.

!!! warning "Setze zuerst ein Anmeldepasswort"
    Ohne eines kann jeder in deinem Netzwerk einen Schlüssel anlegen.

ChatGPT und claude.ai verbinden sich anders. Siehe [Assistenten in der Cloud](mcp-cloud.md).

## Was er darf {#tools}

| Er kann | Er kann nicht |
|---|---|
| Lesen, was gesichert ist und was nicht, wie die Läufe ausgingen, wie voll der Speicher ist und welche [Anomalien](anomalies.md) es gibt, also auffällige Sicherungen | Wiederherstellen, löschen oder aufräumen |
| Dateien in Sicherungen suchen | Einstellungen, Schlüssel oder Speicherorte ändern |
| Eine Sicherung starten, wenn du es erlaubst | Anomalien quittieren, also als erledigt abhaken |
| Eine Sicherung abbrechen, die er gestartet hat | Andere Sicherungen abbrechen |
| Eine Wiederherstellung anfragen, wenn du es erlaubst | Diese Wiederherstellung freigeben |

Eine Sicherung, die er startet, stoppt Container genauso wie deine eigene. Die ganze Liste steht unter [MCP-Tools und Limits](mcp-tools.md).

## Wiederherstellungen anfragen lassen {#restore-requests}

1. Öffne die **Details** des Schlüssels und schalte **Wiederherstellungsanfragen erlauben** ein.
2. Fragt der Assistent, erscheint die Anfrage auf der **Übersicht** und unter **Wiederherstellung**.
3. Klicke auf **Prüfen** und dann auf **Freigeben** oder **Ablehnen**. Ohne Antwort läuft sie nach 24 Stunden ab.

Freigeben kann nur eine angemeldete Person.

## Behalte deine Schlüssel im Blick {#keys}

Jeder Schlüssel hat eine Zeile unter **Verbundene Clients**. In den **Details** benennst du ihn um, ersetzt oder widerrufst ihn und siehst sein Log der letzten 30 Tage. Ein widerrufener Schlüssel ist sofort tot.

![Die Einzelheiten eines Zugriffsschlüssels: was er darf, wann er zuletzt benutzt wurde und sein Protokoll.](assets/screenshots/integrations/mcp-key-dark.png#only-dark)
![Die Einzelheiten eines Zugriffsschlüssels: was er darf, wann er zuletzt benutzt wurde und sein Protokoll.](assets/screenshots/integrations/mcp-key-light.png#only-light)

Das Wiederherstellen der Einstellungen von BombVault widerruft alle Schlüssel. Auch wenn du den [`APP_KEY`](encryption.md#keys), den Hauptschlüssel des Servers, änderst, gelten sie nicht mehr. Klicke dann in den **Details** auf **Schlüssel ersetzen** und trage den neuen beim Assistenten ein.

## Was der Anbieter des Assistenten sieht {#privacy}

Alles, was der Assistent liest, geht an seinen Anbieter: Namen von Containern und VMs, Pläne, Fehlermeldungen, Größen und Dateinamen aus einer Suche. Host-Pfade, Adressen, Passwörter und Befehle entfernt BombVault vorher.

## Clients und Zertifikate {#clients}

Die Liste der Clients, die Einrichtung für Claude Code und Claude Desktop und Hilfe bei [Zertifikaten](mcp-clients.md#tls) stehen unter [Einen MCP-Client einrichten](mcp-clients.md).
