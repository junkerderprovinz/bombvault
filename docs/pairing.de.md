# Deine Server koppeln

Gekoppelte Server bilden eine Gruppe. Sie zeigen einander ihren Status und können Kopien füreinander aufbewahren. Du brauchst zwölf Wörter und eine Freigabe.

![Die Seite Kopplung mit ihren drei Schrittkarten.](assets/screenshots/offsite/pairing-dark.png#only-dark)
![Die Seite Kopplung mit ihren drei Schrittkarten.](assets/screenshots/offsite/pairing-light.png#only-light)

## Schritt für Schritt {#pairing}

Setze zuerst auf beiden Servern ein Anmeldepasswort. Ohne kann jeder, der die Oberfläche öffnet, die Wörter lesen.

1. Öffne auf dem ersten Server **Einstellungen > Kopplung** und klicke auf **Phrase generieren**. Kopiere die zwölf Wörter. Mach das nur auf einem Server.
2. Öffne auf dem zweiten Server dieselbe Seite, klicke auf **Phrase eingeben** und tippe die Wörter ein oder füge sie ein.
3. Vergleiche zurück auf dem ersten Server den Schlüssel unter **Wartet auf Freigabe** mit dem, den der zweite Server zeigt, und klicke auf **Freigeben**.
4. Mach dasselbe auf dem zweiten Server, falls dort der erste wartet.

Als Nächstes vergibst du [Rollen](roles.md).

Behandle die Wörter wie ein Passwort. **Phrase zeigen** zeigt sie noch einmal, und **Gruppe verlassen** nimmt den Server heraus.

## Server an verschiedenen Orten {#relay}

Im selben Netz finden sich die Server von selbst. Sonst nutzen sie ein Relay. Wähle eines in der Karte **Relay**:

| Relay | Wann |
|---|---|
| **ParleyPort** | Die Voreinstellung. Nichts einzurichten. Pro Gruppe bis zu 5 MB/s und 2 GB am Tag. |
| **Selbst gehostet** | Du betreibst den Container [ParleyPort](https://github.com/junkerderprovinz/parleyport). Gib seine Adresse auf jedem Server ein. |
| **Diese Instanz** | Dieses BombVault ist von außen erreichbar. Prüfe **Adresse dieser Instanz von außen**. |

Für **Diese Instanz** muss dein Reverse Proxy `/relay/connect`, `/relay/bridge` und `/relay/ygg` mit WebSockets durchreichen. Für direkte Verbindungen leite außerdem UDP an den Port `3443/udp` des Containers weiter.

Sicherungen laufen nie über ein Relay. Sie gehen direkt zum Speicherort, also müssen die Server ihn auf anderem Weg erreichen.

## Was das Relay sieht {#relay-privacy}

Zwischen den Mitgliedern ist alles verschlüsselt. Das Relay sieht, welches Gerät mit welchem spricht, wann und wie viel.
