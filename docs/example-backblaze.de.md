# Beispiel: nach Backblaze B2 kopieren

Container und die Selbstsicherung sollen auch bei Backblaze B2 liegen. Die Schritte passen auch für Wasabi, Hetzner Object Storage und die meisten anderen S3-Dienste.

## Bei Backblaze {#b2}

1. Lege einen privaten Bucket an, zum Beispiel `tower-backups`.
2. Stelle seinen Lebenszyklus so ein, dass er nur die letzte Version behält. Sonst behält B2 gelöschte Daten und berechnet sie dir.
3. Erstelle unter **Application Keys** einen Schlüssel mit Lese- und Schreibzugriff auf diesen Bucket. Notiere dir die Key ID und den Application Key, denn B2 zeigt ihn nur einmal.

## In BombVault {#example-s3}

1. Öffne **Einstellungen > Speicherorte**, klicke auf **S3-Dienst** und wähle **Backblaze B2**.
2. Gib die Key ID als **Access Key ID** und den Application Key als **Secret Access Key** ein.
3. Gib die Adresse des Buckets als **Endpunkt** ein, etwa `s3.eu-central-003.backblazeb2.com`, und `tower-backups` als **Bucket**.
4. Klicke auf **Verbindung testen**. Dann sollte **Verbindung steht** erscheinen.
5. Lege mit **Neuer Ordner** einen Ordner namens `bombvault` an.
6. Lass **Löschschutz (append-only)** aus, damit BombVault alte Sicherungen entfernen kann.
7. Hake **Container** und **Selbstsicherung** an und klicke auf **Speicherort speichern**.

## Die erste Kopie {#first-copy}

Sie startet nach der nächsten Sicherung oder sofort mit **Jetzt replizieren** in der Karte **Off-site-Kopien**. 200 GB dauern bei 100 Mbit/s etwa viereinhalb Stunden. Spätere Kopien schicken nur, was neu ist. Damit deine Leitung frei bleibt, setze auf der Seite des Speicherorts das **Upload-Limit**, zum Beispiel `5120` KB/s für 5 MB/s.

Es hat geklappt, wenn unter **Schutzstatus** bei **Off-site** **Kopie aktuell** steht.

Danach [lade das Recovery-Kit](recovery-kit.md) noch einmal herunter, damit es den neuen Speicherort kennt.

## Cloudflare R2 {#r2}

Erstelle dort ein Object-Token und füge die S3-Adresse aus dem R2-Dashboard ein. BombVault liest Server und Bucket daraus.
