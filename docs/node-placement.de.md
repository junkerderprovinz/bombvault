# Wohin die Sicherungen eines Knotens gehen

Ein [Knoten](nodes.md) ist ein weiteres BombVault, dessen Sicherungen dein Server zu Hause plant. Dieser Server heißt hier Heiminstanz. Das Ziel der Sicherungen wählst du, wenn du den Knoten hinzufügst. **Ziel ändern** auf seiner Karte ändert es später. Alte Sicherungen bleiben am alten Ort.

| Ziel | Gut für | Kann der Knoten Sicherungen löschen? |
|---|---|---|
| **Empfangsserver dieser Instanz** | Die meisten Fälle | Nein |
| **Ein Speicherort** | Die Heiminstanz hat keinen Platz oder ist schwer erreichbar | Meistens ja |
| **Auf dem Knoten aufbewahren** | Der Knoten ist aus dem Internet erreichbar, die Heiminstanz nicht | Nein |

## Empfangsserver dieser Instanz {#to-receiver}

Gibt es noch keinen, klicke auf **Empfangsserver einrichten** und wähle einen Ordner und einen Port. Fülle dann **Adresse für Knoten** aus:

- `https://…`, wenn der Empfangsserver aus dem Internet erreichbar ist. Dafür leitet ein Reverse Proxy oder Tunnel Anfragen aus dem Internet an ihn weiter, etwa Nginx Proxy Manager oder Cloudflare Tunnel. Ein eigenes Zertifikat fügst du unter **Zertifikat** ein.
- `http://` nur mit einer privaten IP-Adresse und dem Port. Das ist eine aus deinem Heimnetz wie `http://192.168.1.50:8000` oder aus einem VPN, etwa WireGuard `10.0.0.5` oder Tailscale `100.101.102.103`.

Einfaches `http://` an eine öffentliche Adresse lehnt BombVault ab.

Für einen Laptop, der nur zu Hause sichern soll, reicht die Adresse aus dem Heimnetz. Unterwegs warten seine Sicherungen, bis er wieder zu Hause oder über ein VPN verbunden ist.

## Ein Speicherort {#to-location}

Das geht mit S3 und rest-servern, die der Knoten selbst erreicht. Der Knoten braucht eigene [gespeicherte Anmeldedaten](storage-locations.md#sign-ins), andere als die der Heiminstanz. Damit kann er meist löschen, was dort liegt.

## Auf dem Knoten aufbewahren {#keep-on-node}

![Der Schritt Planen mit Auf dem Knoten aufbewahren gewählt, der Adresse https://203.0.113.7:8443 und dem Hinweis zum offenen Port.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![Der Schritt Planen mit Auf dem Knoten aufbewahren gewählt, der Adresse https://203.0.113.7:8443 und dem Hinweis zum offenen Port.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. Gib unter **Adresse des Knotens** seine öffentliche Adresse und einen freien Port ein, etwa `https://203.0.113.7:8443`.
2. Öffne diesen Port in der Firewall des Knotens.

Der Knoten startet den Container `bombvault-node-rest-server`. Die Heiminstanz holt nach jeder Sicherung eine Kopie und schaut jede Stunde nach, ob ihr eine entgangen ist. Ist der Knoten ein Computer, gibt es dieses Ziel nicht.

## Auch off-site kopieren {#copy-onward}

Schalte **Mit den Sicherungen dieser Instanz off-site kopieren** ein. Dann schickt die Heiminstanz die Sicherungen des Knotens nach demselben Plan an ihre eigenen Off-site-Speicherorte. Der Knoten braucht dafür keine Anmeldedaten. Für die Kopien gilt die Aufbewahrungsregel des Knotens, nicht die des Speicherorts. In ein [gemeinsames Repository](shared-repository.md) kopiert die Heiminstanz keine Sicherungen von Knoten.
