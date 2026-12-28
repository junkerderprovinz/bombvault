# VM-Sicherungen einrichten

Für VMs und ZFS-Datasets braucht BombVault eine SSH-Verbindung zu deinem Server. Auf Unraid richtest du sie einmal in etwa fünf Minuten ein. Für TrueNAS siehe [VMs auf TrueNAS](vm-truenas.md).

## 1. SSH einschalten {#step-1}

Öffne in Unraid **Settings > Management Access** und stelle **Use SSH** auf **Yes**. Merke dir den Port, falls er nicht 22 ist.

## 2. Den Schlüssel von BombVault freigeben {#step-2}

Klicke in Unraid oben rechts auf das Terminal-Symbol `>_` und führe das dort aus. Der Container muss `BombVault` heißen, wie in der Vorlage. Der Schlüssel landet auch auf dem Flash-Laufwerk, damit er einen Neustart übersteht.

```sh
K=$(docker exec BombVault cat /config/ssh/id_ed25519.pub)
mkdir -p /root/.ssh /boot/config/ssh && chmod 700 /root/.ssh
grep -qxF "$K" /root/.ssh/authorized_keys 2>/dev/null  || echo "$K" >> /root/.ssh/authorized_keys
grep -qxF "$K" /boot/config/ssh/root.pubkeys 2>/dev/null || echo "$K" >> /boot/config/ssh/root.pubkeys
chmod 600 /root/.ssh/authorized_keys
```

## 3. Die Adresse eintragen {#step-3}

Sieh in Unraid im Tab **Docker** nach, welches Netzwerk in der Zeile von BombVault steht.

| Netzwerk | Was du tust |
|---|---|
| **bridge** (Standard) | Lass **Host SSH: Address**, wie es ist. |
| **br0, macvlan, ipvlan** | Stelle **Settings > Docker > Host access to custom networks** auf **Enabled**. Bearbeite dann den Container und trage bei **Host SSH: Address** die IP deines Servers ein, etwa `192.168.1.10`. |

Ist dein SSH-Port nicht 22, setze auch **Host SSH: Port**. Sitzt der Container in einem anderen VLAN, erlaube ihm im Router den Zugriff auf den SSH-Port des Servers.

## 4. Testen {#step-4}

Öffne in BombVault **Einstellungen > Anbindungen > Host-SSH** und klicke auf **Verbindung testen**. Das Ergebnis sollte grün werden.

![Die Karte Host-SSH nach einem erfolgreichen Test: Verbunden.](assets/screenshots/integrations/host-ssh-dark.png#only-dark)
![Die Karte Host-SSH nach einem erfolgreichen Test: Verbunden.](assets/screenshots/integrations/host-ssh-light.png#only-light)

Öffne dann unter **Sicherungen** eine VM und wähle ihre [Methode](vm-methods.md). Von Haus aus fährt BombVault eine VM für die Sicherung herunter.

## Die Einstellungen {#what-you-configure}

Das sind Felder in der Vorlage des Containers.

| Feld | Variable | Vorgabe |
|---|---|---|
| **Host SSH: Address** | `LIBVIRT_HOST` | `host.docker.internal` |
| **Host SSH: Port** | `LIBVIRT_SSH_PORT` | `22` |
| **Host SSH: User** | `LIBVIRT_SSH_USER` | `root` |

Der Platzhalter `192.168.x.x` gilt als leer. BombVault erzeugt seinen Schlüssel beim ersten Start und bewahrt ihn in `/config/ssh` auf.

!!! warning "Dieser Schlüssel ist root auf deinem Server"
    Er gibt so viel Zugriff wie der Docker-Socket. Betreibe BombVault nur in einem Netz, dem du vertraust.

## Wenn der Test fehlschlägt {#troubleshooting}

Prüfe zuerst, ob der Container den Server erreicht. Nimm deine eigene IP und deinen Port:

```sh
docker exec BombVault timeout 6 bash -c 'echo > /dev/tcp/192.168.1.10/22' && echo OPEN || echo UNREACHABLE
```

Bei `OPEN` erreicht er ihn. Such dann die Meldung, die **Verbindung testen** in BombVault zeigt, in dieser Tabelle:

| Du siehst | Was du tust |
|---|---|
| `UNREACHABLE`, oder der Test hängt | Prüfe Schritt 3. Antwortet die IP des Servers aus `br0` immer noch nicht, nimm die zweite Adresse, die Unraid sich für dieses Netz anlegt. Führe im Unraid-Terminal `ip -4 addr show` aus. Sie steht hinter `inet` beim Eintrag, dessen Name mit `shim-` beginnt. |
| `Permission denied (publickey)` | Wiederhole Schritt 2. Ist der Schlüssel da, lies unten weiter. |
| `Host key verification failed` | Führe `docker exec BombVault rm -f /config/ssh/known_hosts` aus und teste noch einmal. |
| Die Felder fehlen in der Vorlage | Importiere die Vorlage neu. |

Dieser Befehl listet deine VMs über dieselbe Verbindung auf. Setze auch hier deine IP und deinen Port ein:

```sh
docker exec BombVault virsh -c "qemu+ssh://root@192.168.1.10:22/system?keyfile=/config/ssh/id_ed25519&known_hosts=/config/ssh/known_hosts&known_hosts_verify=auto" list --all
```

### Der Schlüssel ist da, wird aber abgelehnt {#persistence}

In Unraid steht dann unter **Tools > System Log** `Authentication refused: bad ownership or modes for directory`. Das passiert, wenn `/root/.ssh` ein Link auf das Flash-Laufwerk ist. Die Einstellung `StrictModes no` erlaubt das. Unraid vergisst sie bei jedem Neustart, führt aber jedes Mal die Datei `/boot/config/go` aus. Öffne sie im Terminal mit `nano /boot/config/go` und füge das am Ende an:

```sh
( for i in $(seq 1 30); do [ -f /etc/ssh/sshd_config ] && break; sleep 2; done
  grep -q '^StrictModes no' /etc/ssh/sshd_config || \
    sed -i '0,/^Match /s/^Match /StrictModes no\n&/' /etc/ssh/sshd_config
  pidof sshd >/dev/null && killall -HUP sshd ) &
```

Führe dieselben Zeilen einmal im Terminal aus, oder starte den Server neu.

## TrueNAS SCALE {#truenas-scale}

Socket, Schlüssel, zvols und VM-Namen findest du unter [VMs auf TrueNAS](vm-truenas.md).
