# Beispiel: nach Backblaze B2 kopieren

Container und die Selbstsicherung, also die Einstellungen von BombVault, sollen auch bei Backblaze B2 liegen. Die Schritte passen auch für Wasabi, Hetzner Object Storage und die meisten anderen S3-Dienste.

## Bei Backblaze {#b2}

1. Lege einen privaten Bucket an, zum Beispiel `tower-backups`.
2. Stelle unter **Lifecycle Settings** ein, dass B2 nur die letzte Version jeder Datei behält. Sonst berechnet es dir auch gelöschte Daten. Deine älteren Sicherungen bleiben, denn sie liegen in eigenen Dateien.
3. Erstelle unter **Application Keys** einen Schlüssel mit Lese- und Schreibzugriff auf diesen Bucket. Notiere dir die Key ID und den Application Key, denn B2 zeigt ihn nur einmal.

## In BombVault {#example-s3}

1. Öffne **Einstellungen > Speicherorte**, klicke auf **S3-Dienst** und wähle **Backblaze B2**.
2. Gib die Key ID als **Access Key ID** und den Application Key als **Secret Access Key** ein.
3. Gib als **Bucket** `tower-backups` ein und als **Endpunkt** die Adresse, die bei Backblaze in der Liste deiner Buckets neben **Endpoint** steht, etwa `s3.eu-central-003.backblazeb2.com`.
4. Klicke auf **Verbindung testen**. Dann sollte **Verbindung steht** erscheinen.
5. Lege mit **Neuer Ordner** einen Ordner namens `bombvault` an.
6. Lass **Löschschutz (append-only)** aus, damit BombVault alte Sicherungen entfernen kann.
7. Hake **Container** und **Selbstsicherung** an und klicke auf **Speicherort speichern**.

## Die erste Kopie {#first-copy}

Sie startet nach der nächsten Sicherung oder sofort mit **Jetzt replizieren** in der Karte **Off-site-Kopien**. 200 GB dauern bei 100 Mbit/s etwa viereinhalb Stunden. Spätere Kopien schicken nur, was neu ist. Damit deine Leitung frei bleibt, setze auf der Seite des Speicherorts das **Upload-Limit**, zum Beispiel `5120` KB/s für 5 MB/s.

Es hat geklappt, wenn unter **Schutzstatus** bei **Off-site** **Kopie aktuell** steht.

Danach [lade das Recovery-Kit](recovery-kit.md) noch einmal herunter, damit es den neuen Speicherort kennt.

## Cloudflare R2 {#r2}

1. Erstelle bei Cloudflare unter R2 ein API-Token mit Lese- und Schreibzugriff auf deinen Bucket.
2. Wähle in BombVault **S3-Dienst**, dann **Cloudflare R2**, und gib **Access Key ID** und **Secret Access Key** des Tokens ein.
3. Füge die S3-Adresse aus den Einstellungen des Buckets als **Endpunkt** ein. BombVault liest Server und Bucket daraus.
