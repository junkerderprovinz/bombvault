# App de Android

La app de Android hace dos cosas, y puedes usar una de ellas o las dos. Copia el propio teléfono, con sus apps y carpetas, y controla las instancias BombVault de tu grupo. La primera vez que la abres te pregunta si quieres **Copiar este móvil**, **Controlar una instancia** o ambas cosas. La otra la puedes añadir más tarde en los ajustes.

Abajo están las pestañas **Resumen**, **Copia**, **Restaurar**, **Historial** y **Instancias**. El resumen muestra la última copia y la siguiente, cómo están tus instancias y, en **Necesita tu atención**, lo que queda pendiente, por ejemplo una clave de recuperación que aún no has apuntado.

## Cómo conseguir la app {#install}

- **Ajustes, Apps:** la tarjeta de la app de Android ofrece el APK de la versión que ejecuta tu servidor, con un código QR para escanear desde el teléfono, y enlaza la ficha de F-Droid.
- **APK:** cada versión tiene `bombvault-android.apk` en su página de lanzamiento, y [este enlace](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) descarga siempre la última compilación. Necesita Android 10 o posterior, y Android te pregunta una vez si la aplicación con la que abres el archivo puede instalar aplicaciones.
- **Google Play:** [BombVault en Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Está firmada con la misma clave que el APK, así que una se instala sobre la otra.
- **F-Droid:** [BombVault en F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid compila la app a partir del código fuente y la firma con su propia clave, así que una versión nueva le llega unos días más tarde. Para cambiar entre la app de F-Droid y el APK, desinstala antes la otra.

Empareja la app con servidores de la versión 9.7.0 o posterior. Un servidor de una versión anterior puede estar en el mismo grupo, pero muestra el teléfono como una instancia normal.

## BombVault en el teléfono {#phone}

BombVault funciona en el propio teléfono y no necesita ningún servidor para ello. Hace falta un teléfono con ARM de 64 bits. restic y rclone vienen con la app, y todas las copias van cifradas.

Mientras BombVault está en marcha ves una notificación que evita que Android lo cierre. Tras reiniciar el teléfono vuelve a arrancar solo. Android pregunta una vez si la app puede enviar notificaciones.

### Lugar de almacenamiento {#storage}

Lo eliges en **Ajustes, Lugar de almacenamiento**:

- **En este móvil:** una carpeta en la memoria del teléfono, en una tarjeta SD o en una memoria USB.
- **En la red:** SMB, SFTP o WebDAV.
- **En la nube:** Google Drive, OneDrive, Dropbox y otros con inicio de sesión en el navegador, servicios como MEGA y Proton Drive con tus datos de acceso, otros con una clave de API o un token de tu cuenta, y Nextcloud, ownCloud, OpenCloud, OxiCloud o Seafile en tu propio servidor. Si tu cuenta usa la verificación en dos pasos, en MEGA, Proton Drive, iCloud Drive e Internxt también puedes escribir el código.
- **Almacenamiento de objetos:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift y muchos más, con **S3 propio** para cualquier otro servicio que funcione como S3.

BombVault prueba la conexión antes de guardar nada, así que una dirección o una contraseña incorrecta se nota enseguida. Cuando queda poco espacio, el resumen te avisa y **Hacer sitio** muestra las copias que puedes borrar. Las copias protegidas y la más reciente se quedan siempre.

### Apps, carpetas y planes {#plans}

En **Copia** eliges las apps y las carpetas, y qué más del teléfono se copia: las redes wifi guardadas, los SMS, el registro de llamadas y los contactos. El plan principal lo copia todo con el horario que fijes. Si quieres, espera a que haya wifi, a que conectes el cargador o a que haya batería suficiente. Puedes añadir planes propios para apps, carpetas o el teléfono, y uno que borra las copias de las apps que quitaste hace tiempo. El mosaico **Copiar ahora** de los ajustes rápidos inicia una copia sin abrir la app.

Con root también se copian los permisos de cada app. Toca una app de la lista si quieres dejar fuera los suyos. Las apps que venían con el teléfono no se copian. BombVault tampoco se copia a sí mismo, sus ajustes van en la copia por su cuenta.

Los SMS, el registro de llamadas y los contactos también necesitan root, porque la app no pide a Android ninguno de esos permisos. Se copian los mensajes de texto recibidos y enviados, pero no las imágenes ni otros adjuntos. Los contactos que pertenecen a una cuenta, como la de Google, vuelven con su sincronización, así que BombVault solo copia los que están únicamente en el teléfono. Los grupos de contactos se quedan fuera.

Las tres últimas copias de cada app y todas las copias de una carpeta se conservan hasta que elijas tu propio número en el plan. En **Historial** puedes escribir una nota en una copia y protegerla. Una copia protegida se queda, diga lo que diga el número.

Cuando una copia falla o se retrasa, BombVault te avisa con una notificación. Puedes desactivar cada tipo de notificación en los ajustes de la app, en Apariencia. Si tus copias van a una memoria USB o una tarjeta que no está conectada, la copia pendiente espera y empieza en menos de un minuto cuando la conectas.

Con root, BombVault detiene una app mientras lee sus datos, para que nada cambie a medias. En Android 13 y posteriores la app conserva sus alarmas y tareas programadas. En versiones anteriores Android las retiene hasta que vuelves a abrir la app, así que allí abre una vez tu mensajería y tu despertador después de una copia.

### Acceso {#access}

**Ajustes, Acceso** muestra lo que BombVault puede hacer en el teléfono:

- **Todos los archivos:** sin este permiso, BombVault no ve tus carpetas. Android abre la página donde lo concedes.
- **Root:** Android no deja que ninguna app lea los datos de otra, así que sin root solo se copian las propias apps. Con root se añaden sus ajustes, cuentas y partidas guardadas, y también las redes wifi, los SMS, el registro de llamadas y los contactos. Tu gestor de root te pregunta una vez, y en la misma página puedes volver a desactivarlo. Algunos gestores de root, como APatch y KernelSU, no preguntan. Permite antes BombVault en su lista de apps.
- **Shizuku:** instala las apps restauradas sin root y sin preguntarte por cada una. Lo inicias tú después de cada reinicio del teléfono. La app muestra las ediciones entre las que puedes elegir y abre la que elijas. La última versión del propio [Shizuku](https://shizuku.rikka.app/download/) es de mayo de 2025. Las bifurcaciones que siguen manteniéndose, como [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) y [la de HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), también funcionan y van mejor con las versiones nuevas de Android.
- **Optimización de batería:** desactívala para BombVault, o Android podría detener una copia por la noche.
- **Reglas de segundo plano del móvil:** los teléfonos de Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung y Asus tienen sus propias reglas para las apps en segundo plano. El botón te lleva allí. Permite BombVault, o puede que una copia programada no empiece.

### Clave de recuperación {#key}

La clave son doce palabras. Escríbelas en papel en **Ajustes, Clave de recuperación** y guarda la nota en un lugar seguro. Sin ellas nadie puede abrir la copia si pierdes el teléfono, ni siquiera tú. Antes de darlo por hecho, la app te pide tres de las palabras.

### Restaurar {#restore}

En **Restaurar** eliges una copia y recuperas todo, todas las apps, todas las carpetas o elementos sueltos. Tú decides qué partes de una app vuelven y si van a su lugar original o a una carpeta que elijas. Sin root, Android te pregunta por cada app que instala, salvo que Shizuku esté en marcha.

Los datos de una app vuelven exactamente como se copiaron, y lo que la app guardó desde entonces se pierde. Los archivos en las carpetas compartidas de una app, como las fotos de una app de mensajería, se quedan. Las redes wifi vuelven en Android 11 y posteriores. Los SMS, las llamadas y los contactos se añaden a lo que hay en el teléfono, y nada aparece dos veces.

Si una app no funciona en este teléfono, BombVault lo dice antes de que empieces. Cuando vuelves a instalar una app que todavía tiene datos en una copia, una notificación te ofrece recuperarlos. Para eso hace falta root.

Con root también puedes conservar el ID de dispositivo de las apps. El teléfono se reinicia entonces una vez al final.

### Cambiar a un teléfono nuevo {#move}

Instala la app en el teléfono nuevo y toca **Traer desde un móvil antiguo**. Conecta la tarjeta SD o la memoria USB, o conéctate al lugar donde está la copia. Después escribe las doce palabras del teléfono antiguo. BombVault muestra lo que ha encontrado, y te llevas todo o una selección, junto con tus planes y ajustes.

## Emparejar con un código QR {#pairing}

1. En cualquier servidor de tu grupo, abre **Ajustes, Emparejamiento** y elige **Mostrar frase**. Aparecen las doce palabras con un código QR al lado.
2. En la app, abre **Ajustes, Instancias** y toca **Emparejar instancia**. Toca **Escanear código QR** y apunta el teléfono al código, o pega o escribe las palabras. La primera vez que abres el escáner, Android pide permiso para la cámara.
3. Después, el teléfono espera en la tarjeta **Esperando aprobación** de **Ajustes, Emparejamiento** en los servidores del grupo. Pulsa **Aprobar** en uno de ellos. Las palabras solas no dejan entrar a ningún dispositivo nuevo, consulta [Emparejar instancias](offsite-recovery.md#pairing).

El teléfono se une al grupo como una instancia más y recibe todos sus servidores. Lee lo que se ejecuta en cada servidor a través del grupo sin iniciar sesión, en casa directamente y fuera de casa mediante el repetidor. Cómo funciona el grupo en sí se explica en [Emparejar instancias](offsite-recovery.md#pairing).

La app se une al grupo a través de su repetidor, también en casa. Si el repetidor de tus instancias está en **Autoalojado**, escanea el código: lleva la dirección del repetidor, y las doce palabras por sí solas no. Con **Esta instancia**, el móvil sigue a tus instancias a ese repetidor y usa **ParleyPort** mientras ese repetidor no funciona.

**Desemparejar**, junto a una instancia, la quita del teléfono. Cuando quitas la última, el teléfono sale del grupo.

## Fuera de casa {#away}

La app prueba primero un servidor en su propia dirección. Cuando no responde, como ocurre con la red móvil, abre en su lugar la interfaz del servidor a través del repetidor del grupo. Un servidor del grupo cuya dirección la app aún no conoce se abre de la misma forma. Si no responden ni la dirección ni el repetidor, la pestaña **Instancias** lo muestra como **Inaccesible**.

Por el repetidor la página llega a lo mismo que alcanza un teléfono emparejado en casa, como se describe más abajo. Iniciar sesión con la contraseña y guardar archivos solo funcionan en la propia dirección del servidor. Las barras de progreso se actualizan cada dos segundos en lugar de de forma continua. Los archivos de la interfaz se quedan en el teléfono tras la primera visita, así que las siguientes cargan más rápido. Un servidor anterior a la 10.0.0 solo se abre en su propia dirección.

La app solo acepta una respuesta si el servidor la firmó con la clave que la app fijó cuando conoció a ese servidor. Si más tarde el servidor responde con otra clave, la app te muestra la huella de la clave nueva y la página solo se abre después de que confíes en ella.

## Cambiar de instancia {#switch}

La pestaña **Instancias** muestra una instancia cada vez, con sus tareas, las últimas ejecuciones y si está **Conectado** o **Inaccesible**. Desde ahí puedes iniciar una tarea o cancelar una que esté en marcha. Si tienes más de una instancia, toca el nombre de arriba para cambiar.

Toca **Abrir la interfaz completa** y las páginas de la instancia se abren en una ventana, en casa directamente y fuera mediante el repetidor. La flecha de volver, junto al nombre de la instancia, la cierra.

## Con sesión iniciada en un teléfono emparejado {#sign-in}

Un teléfono emparejado con tu grupo abre cada uno de sus servidores con la sesión ya iniciada. Antes de cargar una página, pide a ese servidor una sesión a través del grupo, y un servidor solo la entrega a un miembro que sea un teléfono.

Un teléfono emparejado no recibe todo lo que da una contraseña. Su sesión llega a una lista fija de lo que muestra la app: el resumen, las ejecuciones y el registro de actividad, las copias para consultar, iniciar, comprobar y restaurar, las anomalías, la búsqueda de actualizaciones y la página Instancias para consultar, sin los repositorios recibidos ni las fuentes de recogida de sus miembros. En las páginas de copias y de elementos también puede meter un elemento en la programación o sacarlo de ella, rechazarlo, etiquetar una copia, quitar las instantáneas sobrantes de un árbol ZFS y buscar elementos en el almacenamiento de copias. Añadir un elemento sigue quedando para la interfaz web, porque el elemento nuevo se elige entre las carpetas del servidor. Los destinos, los servidores ZFS y los comandos se devuelven sin sus direcciones, credenciales ni secretos.

Una restauración que reemplaza el original copia antes el estado actual: un contenedor, una VM, un conjunto de carpetas, una stack de Compose entera con su carpeta de proyecto, un plugin del flash (se copia el flash) y un volcado de base de datos importado en la base de datos en uso (se copia el contenedor). Si esa copia falla, no se reemplaza nada. Una restauración en una carpeta, y un volcado de base de datos guardado en una carpeta, va a una carpeta nueva dentro de la carpeta de restauración fijada en **Ajustes, Restauración**, y la ventana no ofrece ninguna otra.

En **Otras fuentes**, **De una carpeta de copias antigua** abre el repositorio de otra instancia con su clave o su kit de recuperación. Un repositorio en la red se abre con las credenciales que escribes, que solo se usan para esa sesión y nunca se devuelven. Una carpeta del servidor solo se abre desde dentro de la carpeta de restauración, y cada elemento vuelve como archivos en una carpeta nueva allí: un contenedor o una VM no se recrea desde el teléfono. **Importar desde el plugin Appdata.Backup** y **Tareas de Duplicati, Duplicacy o Borg** requieren iniciar sesión en el propio servidor, porque leen carpetas de cualquier parte del servidor o crean destinos y credenciales.

Una anomalía confirmada o marcada como esperada en el teléfono mantiene las copias antiguas que retiene hasta que alguien inicia sesión con la contraseña y elige **Dejar de conservar las copias antiguas** entre los hallazgos cerrados. Las claves, el kit de recuperación, los depósitos de claves, los ajustes y el borrado de copias requieren iniciar sesión en el propio servidor, y todo lo demás responde que necesita ese inicio de sesión. Por el repetidor se aplica la misma lista, también en un servidor sin contraseña.

Todo teléfono que el grupo haya dejado entrar inicia sesión por sí solo, y no hay ningún interruptor para ello. Un restablecimiento de contraseña cierra la sesión de todos los teléfonos, y los teléfonos vuelven a iniciarla por sí solos. Para dejar fuera un teléfono, elimínalo en la página Instancias.

## Certificados {#certificates}

Un certificado autofirmado se acepta una vez por su huella SHA-256. La app lo pregunta la primera vez que abres la interfaz completa del servidor. Cuando el servidor muestra más tarde otro distinto, la app te avisa y solo lo abre después de que confíes en el certificado nuevo.

## El teléfono en la página Instancias {#instances}

El teléfono tiene su propia tarjeta en la página Instancias de cada servidor del grupo, marcada como app de Android y con el nombre que el teléfono tiene en los ajustes de Android. No tiene marcador porque el teléfono se guarda sus copias para sí. **Eliminar** la quita de la página y termina su sesión al instante, igual que desactivar **Consultar esta instancia** en **Supervisión** dentro de sus detalles. **Eliminar** también retira el acceso que el teléfono recibió para el servidor receptor de este servidor. Sus copias se quedan allí y, cuando vuelvas a activar el teléfono, podrá iniciar sesión en el servidor receptor desde su resumen. Si desactivas un teléfono, conserva ese acceso. El teléfono sigue conociendo las palabras, así que vuelve a aparecer cuando se abre su app, pero desactivado, y no recibe sesión hasta que alguien lo active. Si pierdes un teléfono, elimina su tarjeta en cada servidor, o deja que cada instancia use **Salir del grupo** y empareja de nuevo con palabras nuevas. Salir del grupo también retira el acceso de todos sus teléfonos a los servidores receptores.

Un teléfono emparejado antes de la 10.0.0 empieza a firmar sus llamadas en su primera visita tras la actualización, y cada servidor se queda con la primera clave que recibe del teléfono. Si otra persona que conoce las palabras del grupo llega antes mientras el teléfono está sin conexión, ese servidor rechaza el teléfono desde ese momento y la app ya no puede abrirlo por el repetidor. Para arreglarlo, inicia sesión en ese servidor en un navegador, elige **Olvidar la clave** en la tarjeta del teléfono de la página Instancias y luego **Confirmar olvido**, y abre la app otra vez. El servidor toma la clave propia del teléfono en su siguiente llamada. Si el teléfono vuelve a ser rechazado, otra persona tiene las palabras: deja que cada instancia use **Salir del grupo** y empareja de nuevo con palabras nuevas, como con un teléfono perdido.

## Nodos {#nodes}

Los [nodos](nodes.md) se gestionan en la interfaz web. La sesión de un teléfono emparejado no llega a ellos, así que la app no muestra tarjetas de nodo en la página Instancias, ni la tarjeta **Nodos** en el resumen, ni secciones de nodo en **Copias de seguridad**, y **Mostrar frase** en la ventana **Añadir** responde que hace falta iniciar sesión en el propio servidor. Abre el servidor en un navegador e inicia sesión con la contraseña para añadir un nodo, cambiar adónde van sus copias o restaurar uno de sus elementos.

## Ajustes {#settings}

La rueda dentada abre los ajustes de la app. Además del lugar de almacenamiento, el horario, la clave de recuperación, el acceso y las instancias, ahí encuentras:

- **Apariencia:** claro u oscuro, colores, esquinas, etiquetas, animaciones y más. El aspecto es solo de este teléfono y deja tus instancias como están. Aquí también recuperas los avisos que cerraste.
- **Bloqueo de la app:** pide el bloqueo de pantalla al abrir la app, con huella o cara si quieres, y otra vez pasado el tiempo que elijas.
- **Mosaico «Copiar ahora»:** añade el mosaico a los ajustes rápidos.
- **Copia de seguridad de ajustes:** guarda tus instancias y los ajustes de la app en un archivo y los recupera. Con una contraseña, todo el archivo va cifrado y puede incluir tus datos de acceso. Antes de reemplazar nada, la app muestra lo que contiene el archivo. La tarjeta **Copias automáticas** guarda sola un archivo así cada pocos días y conserva tantos como indiques.
- **Info:** la versión, **Novedades**, los componentes y un **Informe de errores** para guardar como archivo ZIP cuando algo falla. El informe no contiene ninguna contraseña, clave ni frase.

La app habla el idioma de tu teléfono.

## Descargas y subidas {#files}

La sesión de un teléfono emparejado guarda un solo tipo de archivo: un volcado de base de datos se descarga en la carpeta Descargas del teléfono cuando la app abre el servidor en su propia dirección. Para todo lo demás, primero inicia sesión con la contraseña en la propia dirección del servidor. Tras iniciar sesión así, las exportaciones, los kits de recuperación y los ZIP de Flash van a la carpeta Descargas del teléfono, como desde un navegador, e importar ajustes abre el selector de archivos del teléfono. Por el repetidor no se guarda ningún archivo.

## En una pantalla táctil {#touch}

Bajo un dedo nada se resalta al pasar por encima, así que un control se atenúa mientras lo mantienes pulsado, y un botón con el logotipo de una marca se ilumina con el color de la marca hasta que levantas el dedo. Una pulsación larga en un botón cuenta como un toque lento y no abre ningún menú de enlaces. Un toque en un botón en gris muestra por qué está en gris, hasta que toques en otro sitio.

## En un navegador {#browser}

Chrome y Edge pueden instalar la interfaz web de BombVault como una app en su propia ventana, en el teléfono igual que en el ordenador. No se guarda nada en caché, así que una actualización se ve al instante.

## Privacidad {#privacy}

La app no tiene cuentas, ni publicidad, ni analíticas. Solo funciona en segundo plano para copiar el teléfono, si tú lo has pedido. Su [política de privacidad](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) enumera lo que guarda y lo que envía y adónde.
