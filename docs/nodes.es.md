# Nodos

Un nodo es otro BombVault que se ha unido al tuyo con la frase de doce palabras, por ejemplo en un VPS, en un servidor pequeño en casa de un amigo o en un equipo con la [app de escritorio](desktop.md). El BombVault al que se unió, al que esta página llama **instancia base**, puede planificar sus copias: qué copia, cuándo y adónde van. Lo gestionas desde la interfaz web de la instancia base, junto a tus propios elementos.

![La tarjeta del nodo vps-falkenstein en la página Instancias: Conectada, su versión, sus copias en el servidor receptor y cuándo copia cada sección.](assets/screenshots/nodes/card-dark.png#only-dark)
![La tarjeta del nodo vps-falkenstein en la página Instancias: Conectada, su versión, sus copias en el servidor receptor y cuándo copia cada sección.](assets/screenshots/nodes/card-light.png#only-light)

## Cómo funciona {#how-it-works}

- **El nodo crea su propia clave.** Cuando la instancia base lo acoge, el nodo crea la clave de la que derivan su enlace y sus copias, y entrega una copia a la instancia base a través del grupo, sellada solo para ella. Con esa copia, la instancia base llega al nodo y abre sus copias.
- **El nodo no necesita ningún puerto abierto.** La instancia base y el nodo hablan a través del repetidor por un enlace privado propio. La instancia base inicia cada llamada y la firma, y el nodo no le pide nada salvo su saludo. El único destino que necesita un puerto abierto es [guardar las copias en el nodo](#keep-on-node).
- **Las copias nunca pasan por el repetidor.** El nodo las envía directamente al sitio que elegiste: el servidor receptor de la instancia base, uno de sus destinos o un rest-server en el propio nodo.
- **La instancia base planifica las copias del nodo.** Mientras la instancia base planifica un nodo, inicia sus copias, vigila cómo van y envía las alertas. Con **Dejar que este servidor lo planifique** desactivado, el nodo sigue siendo miembro del grupo y hace sus copias según su propio plan.
- **Un servidor copia contenedores y conjuntos de carpetas, un equipo copia carpetas.** Las VMs, la unidad flash, los conjuntos de datos ZFS y la autocopia se quedan en las instalaciones completas.
- **Los nodos añadidos con un archivo compose siguen funcionando.** Un nodo así conserva su `APP_KEY` y su `NODE_HOME`, y esta página también se aplica a él. Los nodos nuevos se unen con la frase.

El enlace usa el repetidor propio de la instancia base cuando su grupo tiene uno, y si no, el repetidor del proyecto.

## Antes de empezar {#before-you-start}

- **Una contraseña de acceso en la instancia base.** Las doce palabras solo aparecen después de volver a iniciar sesión con la contraseña, consulta [Inicio de sesión](configuration.md#login). Liberar un nodo y abrir sus elementos también requieren iniciar sesión.
- **BombVault en la nueva instancia.** En un servidor, instálalo como se describe en [Primeros pasos](getting-started.md#generic-docker-host). En un equipo con Windows o Linux, instala la [app de escritorio](desktop.md#install). Un BombVault que tiene nodos propios no puede convertirse él mismo en nodo.
- **Un sitio para las copias**, uno de los tres de [Adónde van las copias](#placement). El servidor receptor es la opción más segura, porque allí el nodo no puede borrar nada.

## Añadir un nodo {#add}

1. En la instancia base, abre **Instancias** y elige **Añadir** abajo a la derecha.
2. **Tipo.** Elige **Servidor con BombVault** o **Equipo** y después **Siguiente**. Mientras la sección **Conjuntos de datos ZFS** está activada, la ventana ofrece también **Servidor ZFS**, que no ejecuta BombVault y se alcanza por SSH, consulta [Enviar a un servidor ZFS](zfs-datasets.md#replica-push).
3. **Frase.** Elige **Mostrar frase** e inicia sesión otra vez si la instancia base lo pide. Aparecen las doce palabras, y **Copiar** las pone en el portapapeles. Si la instancia base aún no está en ningún grupo, elige **Generar frase** en su lugar. Después introduce las palabras en la nueva instancia:

    - **En un servidor**, abre allí la interfaz web de BombVault, ve a **Ajustes, Emparejamiento**, elige **Introducir frase** e introduce las doce palabras.
    - **En un equipo**, elige **Conectar con mi servidor** en el primer arranque de la app de escritorio, o más tarde **Introducir frase** en **Ajustes, Emparejamiento**, consulta [Unirse a un servidor](desktop.md#join).

    La ventana espera con **Esperando a que el servidor se una…** y después dice **vps-helsinki se ha unido a este servidor.** Elige **Siguiente**.

4. **Planificación.** **Dejar que este servidor lo planifique** está activado. Elige adónde van las copias y rellena lo que pide ese sitio. **Hace copias cada día a las** es la hora a la que empiezan las dos secciones. La instancia base propone media hora después de sus propias copias de contenedores, para que las dos no tiren de los mismos discos a la vez. Más adelante puedes dar a cada sección su propio plan en la tarjeta.

    ![El paso de planificación: el servidor receptor elegido, Dirección para nodos rellenada con una dirección https y Hace copias cada día a las 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![El paso de planificación: el servidor receptor elegido, Dirección para nodos rellenada con una dirección https y Hace copias cada día a las 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Elige **Listo**. La instancia base guarda el plan, le dice al nodo adónde van sus copias, comprueba que llega a ellas y dice **Las copias van a https://backup.tower.example.org.**

Con **Dejar que este servidor lo planifique** desactivado, **Listo** deja al nodo como miembro del grupo que sigue con su propio plan. Su tarjeta tiene el mismo interruptor para activar la planificación más adelante. Mientras la instancia base planifica el nodo, el calendario propio del nodo se salta sus contenedores y carpetas, y la instancia base los inicia en su lugar.

Un equipo funciona igual, con dos diferencias: solo copia carpetas, así que **Hace copias cada día a las** inicia sus carpetas, y no puede guardar sus copias él mismo. Si la dirección del servidor receptor solo funciona dentro de tu red doméstica, el paso lo dice. Un portátil fuera de casa retiene entonces sus copias hasta que vuelve a estar en casa o conectado por una VPN.

### Ejemplo: un VPS que copia al servidor receptor {#example-vps}

La instancia base es un equipo Unraid llamado `tower` que ejecuta el [servidor receptor](offsite-recovery.md#receiving-server). Un proxy inverso lo publica como `https://backup.tower.example.org`. El VPS `vps-helsinki` ejecuta Nextcloud y Caddy, con sus datos en `/srv/appdata`.

1. En el VPS, arranca BombVault con el archivo compose genérico, con su volumen Host Data y `HOST_SOURCE_ROOT` en `/srv/appdata` y una `APP_KEY` propia, consulta [El único ajuste obligatorio](getting-started.md#the-one-required-setting). El puerto está ligado a `127.0.0.1`, así que la interfaz web queda fuera de internet:

    ```yaml
    services:
      bombvault:
        image: junkerderprovinz/bombvault:latest
        restart: unless-stopped
        hostname: vps-helsinki
        container_name: bombvault
        volumes:
          - ./config:/config
          - /var/run/docker.sock:/var/run/docker.sock
          - /srv/appdata:/host/user
        environment:
          APP_KEY: "<64 hex characters>"
          PLATFORM: generic
          HOST_SOURCE_ROOT: /srv/appdata
        ports:
          - "127.0.0.1:3443:3443"
    ```

2. `docker compose up -d`, después abre un túnel con `ssh -L 3443:localhost:3443 vps-helsinki` y abre `https://localhost:3443` en tu ordenador.
3. En `tower`: **Instancias**, **Añadir**, **Servidor con BombVault**, **Siguiente**, **Mostrar frase**. En el VPS: **Ajustes, Emparejamiento**, **Introducir frase**, e introduce las doce palabras.
4. Unos segundos después, la ventana en `tower` dice **vps-helsinki se ha unido a este servidor.** Elige **Siguiente**.
5. Elige **El servidor receptor de esta instancia** y escribe `https://backup.tower.example.org` en **Dirección para nodos**. Los contenedores de la instancia base se copian a las 02:30, así que la ventana propone las 03:00. Déjalo así y elige **Listo**.
6. A las 03:00, la instancia base inicia las copias del nodo. A la mañana siguiente, la tarjeta de `vps-helsinki` en **Instancias** muestra su última copia, y **Copias de seguridad** lista sus contenedores en una sección propia.

Cómo encuentra BombVault los datos de un contenedor en un host Docker normal se describe en [Detección del origen de la copia](configuration.md#backup-source-detection).

## Adónde van las copias {#placement}

Cada nodo tiene un solo destino para sus dos secciones. **Cambiar destino** en su tarjeta lo cambia en cuanto el nodo está en línea. El sitio nuevo recibe repositorios nuevos, y las copias del sitio anterior se quedan donde están.

### El servidor receptor de esta instancia {#to-receiver}

El nodo escribe en el servidor receptor de la instancia base en modo append-only: puede añadir copias, pero no borrar ninguna. Recibe allí un acceso propio con el nombre del nodo y un repositorio por sección en su propia carpeta. La instancia base añade su propia clave a cada repositorio y los poda ella misma, ya que el nodo no puede.

Si la instancia base aún no tiene servidor receptor, el paso lo dice y ofrece **Configurar servidor receptor**. La instancia base no necesita ningún grupo para ello. Elige una carpeta en un recurso compartido y un puerto, pulsa **Configurar y continuar** y luego **Listo** cuando la ventana muestre el servidor, y el paso sigue con él. Los detalles están en [Servidor receptor](offsite-recovery.md#receiving-server).

El nodo llega al servidor en **Dirección para nodos**, que fijas en el paso de planificación o en la ventana **Servidor receptor**. Un nodo suele enviar desde internet, así que la dirección tiene que ser una de estas:

- `https://`, por ejemplo detrás de un proxy inverso, Pangolin o un túnel. Si el servidor muestra un certificado propio en lugar de uno de una autoridad pública, pégalo en formato PEM en **Certificado**.
- `http://` con una dirección IP privada, como `10.0.0.5` en un enlace WireGuard o `100.101.102.103` en Tailscale.

Un `http://` simple hacia una dirección pública se rechaza, porque el nodo enviaría sus copias por internet sin cifrar. Cuando cambias la dirección, la instancia base avisa a cada nodo del receptor, y un nodo que no está se entera en cuanto vuelve.

### Un destino {#to-location}

El nodo escribe en uno de los destinos de la instancia base al que puede llegar por sí mismo: un servicio S3 o un servidor REST, por `https://` o en una dirección privada. Sus repositorios están allí en `bombvault-node-<node id>-containers` y `bombvault-node-<node id>-files`.

El nodo inicia sesión con unas [credenciales guardadas](offsite-recovery.md#sign-ins) creadas para él, que tienen que ser distintas de las que usa la instancia base para escribir en ese destino. Si la ventana dice que no hay ninguna, añade unas primero. Con esas credenciales el nodo suele poder borrar lo que hay en el destino, a diferencia del servidor receptor, y la ventana lo avisa.

### Guardarlas en el nodo {#keep-on-node}

El nodo guarda sus copias él mismo, detrás de su propio rest-server en modo append-only, y la instancia base recoge una copia de cada sección en su propio almacenamiento. Esto sirve para un servidor al que la instancia base no puede ofrecer sitio. Es el único destino que necesita un puerto abierto, y un equipo no lo ofrece.

![El paso de planificación con Guardarlas en el nodo elegido, la dirección https://203.0.113.7:8443 y la nota sobre el puerto abierto.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![El paso de planificación con Guardarlas en el nodo elegido, la dirección https://203.0.113.7:8443 y la nota sobre el puerto abierto.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. En **Dirección del nodo**, escribe dónde llega la instancia base al nodo: su dirección pública y un puerto libre, como `https://203.0.113.7:8443`, sin carpeta detrás. Usa `http://` solo con una dirección privada, como arriba.
2. El nodo arranca el contenedor `bombvault-node-rest-server` en ese puerto, con sus repositorios en la carpeta `bombvault-node` dentro de Host Data. Con `https://` crea un certificado para esa dirección, y la instancia base lo fija.
3. Abre el puerto en el cortafuegos del nodo para que la instancia base pueda llegar a él. Un puerto que ya ocupa otro contenedor en el nodo se rechaza indicando su nombre.

La instancia base recoge una sección justo cuando terminan las copias del nodo de esa sección, y como respaldo cada hora y cuarto, también con **Recogida** desactivada. Lo que la instancia base ha recogido se queda con ella como cualquier [copia recogida](offsite-recovery.md#receiver), incluso cuando el nodo ya no existe. El nodo poda sus propios repositorios cuando la instancia base se lo pide, ya que su rest-server no acepta borrados, y sus conjuntos de carpetas dejan fuera la carpeta `bombvault-node`, para que nunca copie sus propias copias.

### Copias externas con las de la instancia base {#copy-onward}

Activa **Copiar fuera del sitio con las copias de esta instancia** en el paso de planificación o en **Cambiar destino**, y la instancia base copia los contenedores y los conjuntos de carpetas del nodo a los destinos a los que copian sus propios Contenedores y Carpetas, con el mismo plan. El nodo no necesita para ello una carpeta propia ni un plan de copia propio.

- Las copias están en los mismos repositorios que las copias de la instancia base, bajo el host del nodo. Las reglas de la instancia base en el destino no las tocan, y la instancia base las conserva según la regla del nodo, la misma con la que [poda las copias del nodo](#schedule).
- La instancia base lee los repositorios del nodo con su propia clave y escribe con su propio acceso al destino. El nodo no recibe credenciales nuevas, y el servidor receptor sigue en modo append-only. Para un nodo que guarda sus copias él mismo, la instancia base copia lo que ha recogido.
- Los repositorios del nodo tienen ajustes de chunker propios, así que sus copias comparten pocos datos con las de la instancia base en el destino.
- En un destino append-only no se poda nada, igual que con las copias propias de la instancia base. Un [repositorio compartido](offsite-recovery.md#shared-repository) no recibe copias de un nodo, porque su propietario lo poda según las reglas de los servidores del grupo.
- La tarjeta muestra **Las copias van a** y los destinos. Una copia que falla cuenta como error en la tarjeta y envía una alerta, consulta [Vigilar tus nodos](#watch).
- Desactivado, la instancia base ya no copia nada. Las copias que ya existen se quedan, y las reglas de la instancia base siguen sin tocarlas.

#### Ejemplo: un VPS copiado a B2 con los contenedores de la instancia base {#example-copy-onward}

`tower` conserva 7 copias de cada contenedor en **Cuánto tiempo conservar** y copia sus Contenedores a un bucket de B2 cada noche a las 04:00. El bucket conserva las últimas 14. `vps-helsinki` copia al servidor receptor de `tower`, donde sus copias se podan según las mismas 7. Con el interruptor activado, `tower` copia también los contenedores del VPS al bucket a las 04:00. El bucket guarda entonces 14 copias de cada contenedor de `tower` y 7 de cada contenedor del VPS.

## Cuándo copian los nodos {#schedule}

La instancia base lleva el calendario de cada nodo que planifica. La tarjeta muestra un plan por sección, como **Contenedores** *Diario a las 2:00* y **Carpetas** *Semanal (dom) a las 4:00*, y la tarjeta de un equipo muestra solo **Carpetas**. Un clic abre el mismo editor que en [Calendarios](schedules.md#plans), y un cambio se guarda al momento.

![El plan de los contenedores de un nodo abierto desde su tarjeta, con Desactivado, Diario, Semanal, Cada N días y Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![El plan de los contenedores de un nodo abierto desde su tarjeta, con Desactivado, Diario, Semanal, Cada N días y Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **Un nodo que no estaba** inicia las copias que se perdió en cuanto vuelve. La instancia base mira cada cinco minutos. Un equipo que estaba apagado o en reposo hace lo mismo.
- **A un nodo ocupado** se le vuelve a preguntar cinco minutos después.
- **Un equipo retiene una copia pendiente** mientras funciona con batería, está en una red de uso medido, alguien la ha pausado en él o no llega al sitio adonde van sus copias. Su tarjeta muestra entonces **Copia en espera** con el motivo, como **Con batería**, junto a **Última copia**.
- **Mientras la instancia base poda** las copias antiguas de un nodo, el nodo no inicia nada hasta que termina. En el servidor receptor y en el propio nodo, esa ventana se abre cada domingo a las 03:00 y dura hasta seis horas. En un destino, sigue el plan de copia externa de la instancia base para ese destino. La instancia base conserva las copias según su propia regla para la sección en **Cuánto tiempo conservar**, o según la regla del destino cuando este tiene una.
- **En la lista de ejecuciones del nodo**, las copias y las restauraciones que inició la instancia base aparecen como iniciadas por ella.

## Vigilar tus nodos {#watch}

La tarjeta **Nodos** del resumen reúne tus nodos: cuántos están conectados y cuáles tienen errores o anomalías abiertas o están inactivos. Aparece en cuanto tienes un nodo. Un clic lleva a **Instancias**, donde cada nodo tiene su propia tarjeta con su última copia y sus errores.

![La tarjeta Nodos del resumen: uno de tres nodos conectado, dos errores, una anomalía y un nodo inactivo.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![La tarjeta Nodos del resumen: uno de tres nodos conectado, dos errores, una anomalía y un nodo inactivo.](assets/screenshots/nodes/overview-card-light.png#only-light)

La instancia base envía una alerta por episodio a través de sus [canales de notificación](notifications.md), y la siguiente solo cuando ese episodio ha terminado:

- **Ha fallado una copia**, por ejemplo *BombVault: vps-helsinki: backup failed*, con el elemento y el motivo. Una copia posterior de ese elemento que salga bien termina el episodio.
- **El nodo está fuera de alcance**, por ejemplo *BombVault: vps-helsinki is out of reach*. La instancia base espera lo que marque el interruptor de hombre muerto más corto de los repositorios del nodo, 26 horas si no lo cambias, o 6 horas mientras el nodo todavía no tiene destino.
- **Ha fallado una copia externa**, por ejemplo *BombVault: vps-helsinki: off-site copy failed*, cuando la instancia base no ha podido copiar las copias del nodo a uno de sus destinos. La siguiente copia que sale bien termina el episodio.

La supervisión del receptor de la instancia base también cuida de cada repositorio de un nodo, con un interruptor de hombre muerto y un `restic check` diario a las 04:00, consulta [Receptor y recolector](offsite-recovery.md#receiver).

## Los elementos de un nodo {#entries}

En **Copias de seguridad**, las listas Contenedores y Carpetas tienen una sección para cada nodo debajo de tus propios elementos, y un equipo solo tiene una en la lista Carpetas. El contenedor del propio nodo no aparece. **Copiar ahora** en el menú de un elemento inicia su copia en el nodo, y **Abrir** abre su página.

En la sección de un nodo de la lista Carpetas, **Añadir conjunto de carpetas** añade un conjunto de carpetas en el nodo, y **Editar** en el menú de un conjunto lo cambia. Ambos abren la misma ventana que para tus propios conjuntos. El selector de carpetas de esa ventana recorre las carpetas del nodo, pero no crea carpetas nuevas allí.

![La sección del nodo vps-falkenstein en la lista Contenedores: nextcloud, nextcloud-db, caddy y uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![La sección del nodo vps-falkenstein en la lista Contenedores: nextcloud, nextcloud-db, caddy y uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

La página de un elemento de un nodo dice **En** y el nombre del nodo, y lista sus copias. **Restaurar** en una de ellas restaura el elemento en el nodo y reemplaza lo que hay ahora. Para ello se detiene el contenedor, igual que en la instancia base.

![La página de nextcloud en vps-falkenstein con sus copias y un botón Restaurar junto a cada una.](assets/screenshots/nodes/entry-dark.png#only-dark)
![La página de nextcloud en vps-falkenstein con sus copias y un botón Restaurar junto a cada una.](assets/screenshots/nodes/entry-light.png#only-light)

A través de la instancia base llegas a una lista fija de rutas propias del nodo: sus contenedores, conjuntos de carpetas, ejecuciones y anomalías, y copiarlos y restaurarlos. Los ajustes, las claves y el almacenamiento del nodo quedan fuera de alcance, y nada en esa lista borra. Consulta [Los nodos en la API](api.md#nodes).

## Volver a conectar y liberar {#replace-release}

**Volver a conectar** en la tarjeta de un nodo vuelve a mostrar las doce palabras, tras iniciar sesión con la contraseña. Úsalo cuando el nodo se ha instalado de nuevo, en el mismo servidor o en otro: instala allí BombVault, introduce las palabras en **Ajustes, Emparejamiento** y apaga el servidor antiguo si sigue en marcha. El nodo recupera su clave por el enlace del grupo y encuentra sus copias. La instancia base guarda de cada nodo sus conjuntos de carpetas, sus contenedores con lo necesario para volver a crearlos y sus ejecuciones, y se lo devuelve todo antes de la siguiente copia, así que el nodo puede restaurar un contenedor que ya no existe. En un servidor nuevo, un nodo que guarda sus copias él mismo empieza con repositorios vacíos. Sus copias anteriores siguen en las que recogió la instancia base.

Un BombVault que funcionaba por su cuenta antes de ocupar el lugar del nodo sigue con su propio plan, y su tarjeta indica que espera a ser planificado. En cuanto activas **Dejar que este servidor lo planifique**, sus copias van adonde iban las del nodo antiguo, y la instancia base le devuelve lo que guardó.

Un nodo añadido con un archivo compose vuelve con ese mismo archivo: la misma `APP_KEY` y el mismo `NODE_HOME` lo convierten de nuevo en el mismo nodo. Dos servidores con la misma `APP_KEY` cuentan como un solo nodo, así que nunca ejecutes los dos.

**Liberar** deja ir a un nodo. Deja de recibir órdenes de la instancia base y ya no copia nada para ella. Sus copias se quedan donde están, igual que cada copia que recogió la instancia base. Su acceso en el servidor receptor desaparece, y la instancia base deja de vigilar sus repositorios. Un nodo que no está cuando lo liberas conserva su tarjeta como **Liberándose** hasta que se entera. Para que la instancia base vuelva a planificarlo, añádelo con **Añadir** como un nodo nuevo.

## Seguridad {#security}

Si alguien toma la instancia base, controla también sus nodos, y un nodo servidor tiene en sus manos el Docker de su servidor, que allí equivale a root. Protege la instancia base con una contraseña y mantenla fuera de internet. Si alguien toma un nodo, no consigue ningún otro nodo ni el repositorio de ningún otro nodo, y no puede borrar el historial en el servidor receptor. Los detalles están en [Los nodos en el modelo de seguridad](configuration.md#nodes).

El [kit de recuperación](offsite-recovery.md#recovery-kit) tiene un capítulo **Nodes** con la clave de cada nodo, su contraseña de restic y sus repositorios, para que puedas recuperar un nodo o restaurar sus copias solo con restic.
