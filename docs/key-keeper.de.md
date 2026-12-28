# Schlüsselhüter

Ein zweiter Server in deiner Gruppe kann eine versiegelte Kopie deines Recovery-Kits aufbewahren. Er kann sie nicht öffnen. Du öffnest sie mit einem Wiederherstellungscode.

## Eine Hinterlegung anlegen {#key-keeper}

Du brauchst eine [Gruppe](pairing.md) und ein Anmeldepasswort.

1. Schalte auf der Seite [**Instanzen**](roles.md) auf der Karte des anderen Servers **Schlüsselhüter** ein und wähle **Hinterlegen**.
2. Schreib dir den **Wiederherstellungscode** auf. Er erscheint nur einmal.

    ![Das Fenster mit dem Wiederherstellungscode: zwanzig Zeichen in vier Gruppen, einmal gezeigt.](assets/screenshots/offsite/recovery-code-dark.png#only-dark)
    ![Das Fenster mit dem Wiederherstellungscode: zwanzig Zeichen in vier Gruppen, einmal gezeigt.](assets/screenshots/offsite/recovery-code-light.png#only-light)

3. Klicke auf **Ich habe den Code aufgeschrieben**.

Die Hinterlegung aktualisiert sich selbst, wenn sich dein Kit ändert. Verlierst du den Code, öffne auf deinem eigenen Server **Instanzen > Hinterlegung** und klicke auf **Neuen Code erstellen**. Das geht nur, solange dieser Server noch läuft.

!!! warning "Zwei Dinge gut aufheben"
    Du brauchst die zwölf Wörter der Gruppe und den Wiederherstellungscode. Ohne den Code kann niemand die Kopie öffnen.

## Wenn der Server weg ist {#use}

1. Starte auf dem neuen Server den [Notfall-Assistenten](emergency.md) und wähle **Meine Gruppe fragen**. Gib die zwölf Wörter ein.
2. Wähle die Hinterlegung und fordere sie an.
3. Öffne auf dem Schlüsselhüter **Instanzen > Hinterlegung** und klicke innerhalb eines Tages auf **Erlauben**.
4. Tippe auf dem neuen Server den Wiederherstellungscode ein. Dafür hast du nach dem Klick auf **Erlauben** 30 Minuten.
