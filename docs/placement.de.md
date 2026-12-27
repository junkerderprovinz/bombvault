# Wohin ein Eintrag geht

Von Haus aus geht jeder Eintrag dorthin, wohin sein Bereich geht.

## Je Bereich {#placement-defaults}

Die Karte **Speicherorte je Bereich** zeichnet jeden Bereich mit Linien zu seinen Speicherorten. Ein Klick auf eine Linie schaltet sie ein oder aus. **Schalter** zeigt dasselbe als Knöpfe.

Die Änderung gilt ab der nächsten Sicherung. Schon gemachte Sicherungen bleiben, wo sie sind, und lassen sich weiter wiederherstellen.

- **Lokal aus:** Der Bereich sichert direkt an den Off-site-Ort. BombVault fragt vorher.
- **Alles aus:** Beim Bereich steht **Nicht gesichert**.

## Je Eintrag {#placement}

1. Öffne den Eintrag unter **Sicherungen**, dann seinen Tab **Einstellungen**.
2. Lass in **Zeitplan und Speicherort** die Orte leuchten, die seine Sicherungen bekommen sollen. Einer muss an bleiben.

Ein Eintrag mit eigener Wahl folgt seinem Bereich nicht mehr. **Vorgabe übernehmen** holt ihn zurück und sagt vorher, was sich ändert.

Ein Ort, der den Eintrag nicht mehr bekommt, zeigt **Nur frühere Sicherungen**. Wiederherstellen kannst du von dort weiter.

Die Karte zählt auch die Standorte, an denen der Eintrag liegt, und sagt, ob 3-2-1 erfüllt ist: drei Kopien, zwei Medien, eine außer Haus. Die zwei Medien kann BombVault nicht prüfen.

## Direkte Repositorys {#direct-repositories}

Ist **Lokal** dunkel, wird ein Eintrag direkt an den Off-site-Ort geschrieben, in einen Ordner neben dem normalen, der auf `-direct` endet. BombVault legt ihn an und gibt ihm Anmeldedaten, Limits und Aufbewahrungsregel des Speicherorts. Von dort wird der Eintrag an seine anderen Orte kopiert.

Ist dein Schlüssel auf einen Ordner beschränkt, erreicht er den Ordner `-direct` daneben nicht. Beschränk den Schlüssel auf den Ordner darüber.

## Außer Haus {#off-the-premises}

Entfernte Speicherorte gelten als außer Haus. Steht dein rest-server im selben Gebäude? Schalte in seiner Karte **Verbindung** die Option **Außer Haus** aus. Das ändert nur die 3-2-1-Zählung.
