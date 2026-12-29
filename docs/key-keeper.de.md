# Schlüsselhüter

Ein zweiter Server in deiner Gruppe kann eine versiegelte Kopie deines Recovery-Kits aufbewahren. Er kann sie nicht öffnen. Du öffnest sie mit einem deiner fünf Wiederherstellungscodes.

## Eine Hinterlegung anlegen {#key-keeper}

Du brauchst eine [Gruppe](pairing.md), ein Anmeldepasswort und einen unbenutzten [Wiederherstellungscode](encryption.md#one-password).

1. Schalte auf der Seite [**Instanzen**](roles.md) auf der Karte des anderen Servers **Schlüsselhüter** ein.
2. Hast du noch keine Wiederherstellungscodes, klicke in dem Fenster auf **Codes erstellen** und sichere alle fünf.
3. Klicke auf **Hinterlegen**.

Die Hinterlegung aktualisiert sich selbst, wenn sich dein Kit ändert. Jeder Code gilt einmal. Hast du einen benutzt, öffnen die übrigen die Kopie weiter. Wie viele Codes noch übrig sind, siehst du auf deinem eigenen Server unter **Instanzen > Hinterlegung**. Dort erstellst du auch neue. Die fünf neuen ersetzen die alten, und deine Schlüsselhüter bekommen eine frische Kopie.

!!! warning "Zwei Dinge gut aufheben"
    Du brauchst die zwölf Wörter der Gruppe und einen Wiederherstellungscode. Ohne Code kann niemand die Kopie öffnen.

!!! note "Hinterlegungen aus einer älteren Version"
    Sie öffnen sich mit dem einzelnen Code, den du damals aufgeschrieben hast. Sobald auf beiden Servern ein aktuelles BombVault läuft und du Wiederherstellungscodes hast, ersetzt dein Server die Kopie. Bis dahin steht unter **Instanzen > Hinterlegung**, dass du den alten Code noch brauchst.

## Wenn der Server weg ist {#use}

1. Starte auf dem neuen Server den [Notfall-Assistenten](emergency.md) und wähle **Meine Gruppe fragen**. Gib die zwölf Wörter ein.
2. Wähle die Hinterlegung und fordere sie an.
3. Öffne auf dem Schlüsselhüter **Instanzen > Hinterlegung** und klicke innerhalb eines Tages auf **Erlauben**.
4. Tippe auf dem neuen Server einen der Wiederherstellungscodes ein. Dafür hast du nach dem Klick auf **Erlauben** 30 Minuten.
