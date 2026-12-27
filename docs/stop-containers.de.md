# Wie Container gestoppt werden

Ein Container wird gestoppt, während seine Daten gelesen werden, damit sich Dateien nicht mittendrin ändern. Mit den Einstellungen auf dieser Seite verkürzt du den Stopp oder baust Schritte drumherum.

## Nur für einen Snapshot stoppen {#snapshot-instead-of-stop}

Liegen alle Daten eines Containers auf ZFS, stoppt BombVault ihn nur für einen Snapshot, meist ein paar Sekunden. Die Sicherung wird dann aus dem Snapshot gelesen. Das ist von Haus aus an: **Einstellungen > Zeitplan > Container auf ZFS nur für einen Snapshot stoppen**.

Dafür braucht es die [SSH-Verbindung zum Host](vm-backup-ssh-setup.md) und auf TrueNAS die Capability `SYS_CHROOT`. Ein Container mit einem Teil der Daten anderswo bleibt für die ganze Sicherung gestoppt, und der Lauf sagt, warum.

## Auch andere Container stoppen {#commands}

Im Tab **Einstellungen** des Containers:

- **Andere Container stoppen** nennt Container, die mit diesem zusammen gestoppt werden, etwa seine Datenbank.
- **Befehle vorher und nachher** laufen mit `sh -c` im Container. Schlägt der Befehl vor der Sicherung fehl, läuft die Sicherung nicht.

Danach starten die Container in der Reihenfolge ihrer `depends_on` aus Compose. Von Haus aus muss sich jeder gesund melden, bevor der nächste startet. **Vor dem Start des nächsten warten, bis Abhängigkeiten gesund sind** und das **Gesundheits-Timeout pro Container** (120 s, von 5 bis 3600 s) stehen unter **Einstellungen > Zeitplan > Reihenfolge**.

Container, die sich das Netz mit einem gestoppten teilen, etwa Apps hinter einem VPN-Container, stoppen und starten mit ihm.

Startet ein Container nicht wieder, wird er beim Lauf und in einer Benachrichtigung genannt.

## Ganze Stacks auf einmal {#whole-stacks}

**Einstellungen > Zeitplan > Stacks gemeinsam sichern** ist von Haus aus aus. Eingeschaltet stoppt ein geplanter Lauf alle Container eines Compose-Stacks, sichert sie nacheinander und startet den Stack wieder.

- Der Stack steht still, bis sein letzter Container kopiert ist. Liegen alle Daten auf ZFS, steht er nur für die Snapshots still.
- Laufende Container des Stacks, die nicht im Zeitplan sind, werden auch gestoppt.
- Ist eine App beschäftigt, wartet der ganze Stack.
- **Jetzt sichern** bei einem einzelnen Container lässt den Rest des Stacks weiterlaufen.

## Nach der Sicherung aktualisieren {#updates}

| Einstellung unter **Einstellungen > Zeitplan** | Was sie macht |
|---|---|
| **Container nach erfolgreicher Sicherung aktualisieren** | Holt ein neueres Image, sobald die Sicherung fertig ist. Von Haus aus aus. Startet das neue Image nicht, kehrt der Container zum alten zurück. |
| **Altes Image nach Update entfernen** | Löscht das alte Image, sofern kein anderer Container es nutzt. |
| **Unraids Update-Status nach dem Aktualisieren eines Containers auffrischen** | Räumt Unraids Update-Hinweis weg. |

Auf der Seite eines Containers kannst du das Aktualisieren anders einstellen.
