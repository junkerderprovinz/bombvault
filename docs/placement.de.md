# Wohin ein Eintrag geht

Von Haus aus nutzt jeder Eintrag die Speicherorte seines Bereichs. Ein Bereich sind alle Einträge einer Art, etwa **Container** oder **VMs**.

## Je Bereich {#placement-defaults}

Öffne **Einstellungen > Speicherorte**. Die Karte **Speicherorte je Bereich** zeichnet jeden Bereich mit Linien zu seinen Speicherorten. Ein Klick auf eine Linie schaltet sie ein oder aus. **Schalter** zeigt dasselbe als Knöpfe.

Die Änderung gilt ab der nächsten Sicherung. Schon gemachte Sicherungen bleiben, wo sie sind, und lassen sich weiter wiederherstellen.

- **Lokal aus:** Der Bereich sichert direkt an den Off-site-Ort, auch die Einträge, die schon Sicherungen haben. BombVault fragt vorher.
- **Alles aus:** Beim Bereich steht **Nicht gesichert**.

## Je Eintrag {#placement}

1. Öffne den Eintrag unter **Sicherungen**, dann seinen Tab **Einstellungen**.
2. Klicke in der Karte **Zeitplan und Speicherort** die Orte an oder ab. Die eingeschalteten leuchten und bekommen seine Sicherungen. Einer muss an bleiben.

Ein Eintrag mit eigener Wahl folgt seinem Bereich nicht mehr. **Vorgabe übernehmen** holt ihn zurück und sagt vorher, was sich ändert.

Ein Ort, der den Eintrag nicht mehr bekommt, zeigt **Nur frühere Sicherungen**. Wiederherstellen kannst du von dort weiter.

Die Karte **Zeitplan und Speicherort** zählt auch die Standorte, an denen der Eintrag liegt, und sagt, ob 3-2-1 erfüllt ist: drei Kopien, zwei Medien, eine außer Haus. Die zwei Medien kann BombVault nicht prüfen.

## Direkte Repositorys {#direct-repositories}

Ist **Lokal** ausgeschaltet, wird ein Eintrag direkt an den Off-site-Ort geschrieben, in einen Ordner neben dem normalen, der auf `-direct` endet. BombVault legt ihn an und gibt ihm Anmeldedaten, Limits und Aufbewahrungsregel des Speicherorts. Von dort wird der Eintrag an seine anderen Orte kopiert.

Hast du den Zugangsschlüssel beim Cloud-Anbieter auf einen Ordner beschränkt, erreicht BombVault den Ordner `-direct` daneben nicht. Gib dem Schlüssel dort Zugriff auf den Ordner darüber.

## Außer Haus {#off-the-premises}

Entfernte Speicherorte gelten als außer Haus. Steht dein rest-server im selben Gebäude? Schalte in seiner Karte **Verbindung** die Option **Außer Haus** aus. Das ändert nur die 3-2-1-Zählung.
