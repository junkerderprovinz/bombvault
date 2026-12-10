# App de Android

La app de Android lleva a tu teléfono todos los servidores BombVault de tu grupo. Arranca con una lista de tus servidores y, encima, el registro de actividad de todos ellos, las mismas líneas que muestra el resumen, y abre la vista de teléfono del servidor que toques. La app no copia nada por sí misma.

![La pantalla de inicio de la app: el registro de actividad de todos los servidores arriba y debajo la lista de servidores.](assets/screenshots/android/start-dark.png#only-dark)
![La pantalla de inicio de la app: el registro de actividad de todos los servidores arriba y debajo la lista de servidores.](assets/screenshots/android/start-light.png#only-light)

## Cómo conseguir la app {#install}

- **Ajustes, Apps:** la tarjeta de la app de Android ofrece el APK de la versión que ejecuta tu servidor, con un código QR para escanear desde el teléfono, y enlaza la ficha de F-Droid.
- **APK:** cada versión tiene `bombvault-android.apk` en su página de lanzamiento, y [este enlace](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) descarga siempre la última compilación. Necesita Android 10 o posterior, y Android te pregunta una vez si la aplicación con la que abres el archivo puede instalar aplicaciones.
- **Google Play:** [BombVault en Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Está firmada con la misma clave que el APK, así que una se instala sobre la otra.
- **F-Droid:** [BombVault en F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid compila la app a partir del código fuente y la firma con su propia clave, así que una versión nueva le llega unos días más tarde. Para cambiar entre la app de F-Droid y el APK, desinstala antes la otra.

Empareja la app con servidores de la versión 9.7.0 o posterior. Un servidor de una versión anterior puede estar en el mismo grupo, pero muestra el teléfono como una instancia normal, y la app solo lee la actividad de ese servidor después de iniciar sesión.

## Emparejar con un código QR {#pairing}

1. En cualquier servidor de tu grupo, abre **Ajustes, Emparejamiento** y elige **Mostrar frase**. Aparecen las doce palabras con un código QR al lado.
2. En la app, toca **Escanear código QR** y apunta el teléfono al código. También puedes pegar o escribir las palabras.
3. La app muestra la lista de servidores de ese grupo antes de guardar nada. **Añadir todos** añade todos de una vez.
4. Después, el teléfono espera en la tarjeta **Esperando aprobación** de **Ajustes, Emparejamiento** en los servidores del grupo. Pulsa **Aprobar** en uno de ellos y la app muestra los servidores como **Conectada**. Las palabras solas no dejan entrar a ningún dispositivo nuevo, consulta [Emparejar instancias](offsite-recovery.md#pairing).

Después el teléfono se une al grupo como una instancia más. Lee lo que se ejecuta en cada servidor a través del grupo sin iniciar sesión, en casa directamente y fuera de casa mediante el repetidor. Cómo funciona el grupo en sí se explica en [Emparejar instancias](offsite-recovery.md#pairing).

La app se une al grupo a través del repetidor, también en casa. Si tus instancias usan **Sin repetidor**, elige uno en **Ajustes, Emparejamiento** antes de escanear el código.

## Fuera de casa {#away}

La app prueba primero un servidor en su propia dirección. Cuando no responde, como ocurre con la red móvil, abre en su lugar la interfaz del servidor a través del repetidor del grupo. Un servidor del grupo cuya dirección la app aún no conoce se abre de la misma forma. Si no responden ni la dirección ni el repetidor, la pantalla de inicio lo indica en la tarjeta del servidor.

Por el repetidor la página llega a lo mismo que alcanza un teléfono emparejado en casa, como se describe más abajo. Iniciar sesión con la contraseña y guardar archivos solo funcionan en la propia dirección del servidor. Las barras de progreso se actualizan cada dos segundos en lugar de de forma continua. Los archivos de la interfaz se quedan en el teléfono tras la primera visita, así que las siguientes cargan más rápido. Un servidor anterior a la 10.0.0 solo se abre en su propia dirección.

La app solo acepta una respuesta si el servidor la firmó con la clave que la app fijó cuando conoció a ese servidor. Si más tarde el servidor responde con otra clave, la pantalla de inicio muestra la huella de la clave nueva y la página solo se abre después de que confíes en ella.

## Cambiar de servidor {#switch}

Con un servidor abierto, la parte superior de su resumen muestra el nombre del servidor, con una flecha de retroceso delante. La flecha lleva al resumen de la app, la pantalla de inicio, que lista todos los servidores que la app conoce con su estado: **Conectado**, **Sin conexión**, **Inicio de sesión necesario** o **Comprobar certificado**. Un servidor del grupo que no responde figura como **Inactiva**, en gris, con la última vez que el grupo lo vio, y uno del que la app aún no ha sabido nada dice **Comprobando**. Cada vez que se conecta, la app lee la lista del grupo de una de sus instancias, así que también aparece una instancia que nunca conoció por el repetidor, por ejemplo una que estaba apagada cuando el teléfono se unió. Toca otro servidor ahí para abrirlo, directamente en casa y por el repetidor en cualquier otro sitio.

## Con sesión iniciada en un teléfono emparejado {#sign-in}

Un teléfono emparejado con tu grupo abre cada uno de sus servidores con la sesión ya iniciada. Antes de cargar una página, pide a ese servidor una sesión a través del grupo, y un servidor solo la entrega a un miembro que sea un teléfono.

Un teléfono emparejado no recibe todo lo que da una contraseña. Su sesión llega a una lista fija de lo que muestra la app: el resumen, las ejecuciones y el registro de actividad, las copias para consultar, iniciar, comprobar y restaurar, las anomalías, la búsqueda de actualizaciones y la página Instancias para consultar, sin los repositorios recibidos ni las fuentes de recogida de sus miembros. En las páginas de copias y de elementos también puede meter un elemento en la programación o sacarlo de ella, rechazarlo, etiquetar una copia, quitar las instantáneas sobrantes de un árbol ZFS y buscar elementos en el almacenamiento de copias. Añadir un elemento sigue quedando para la interfaz web, porque el elemento nuevo se elige entre las carpetas del servidor. Los destinos, los servidores ZFS y los comandos se devuelven sin sus direcciones, credenciales ni secretos.

Una restauración que reemplaza el original copia antes el estado actual: un contenedor, una VM, un conjunto de carpetas, una stack de Compose entera con su carpeta de proyecto, un plugin del flash (se copia el flash) y un volcado de base de datos importado en la base de datos en uso (se copia el contenedor). Si esa copia falla, no se reemplaza nada. Una restauración en una carpeta, y un volcado de base de datos guardado en una carpeta, va a una carpeta nueva dentro de la carpeta de restauración fijada en **Ajustes, Restauración**, y la ventana no ofrece ninguna otra.

En **Otras fuentes**, **De una carpeta de copias antigua** abre el repositorio de otra instancia con su clave o su kit de recuperación. Un repositorio en la red se abre con las credenciales que escribes, que solo se usan para esa sesión y nunca se devuelven. Una carpeta del servidor solo se abre desde dentro de la carpeta de restauración, y cada elemento vuelve como archivos en una carpeta nueva allí: un contenedor o una VM no se recrea desde el teléfono. **Importar desde el plugin Appdata.Backup** y **Tareas de Duplicati, Duplicacy o Borg** requieren iniciar sesión en el propio servidor, porque leen carpetas de cualquier parte del servidor o crean destinos y credenciales.

Una anomalía confirmada o marcada como esperada en el teléfono mantiene las copias antiguas que retiene hasta que alguien inicia sesión con la contraseña y elige **Dejar de conservar las copias antiguas** entre los hallazgos cerrados. Las claves, el kit de recuperación, los depósitos de claves, los ajustes y el borrado de copias requieren iniciar sesión en el propio servidor, y todo lo demás responde que necesita ese inicio de sesión. Por el repetidor se aplica la misma lista, también en un servidor sin contraseña.

Todo teléfono que el grupo haya dejado entrar inicia sesión por sí solo, y no hay ningún interruptor para ello. Un restablecimiento de contraseña cierra la sesión de todos los teléfonos, y los teléfonos vuelven a iniciarla por sí solos. Para dejar fuera un teléfono, elimínalo en la página Instancias.

## Certificados {#certificates}

Un certificado autofirmado se acepta una vez por su huella SHA-256. Cuando el servidor muestra más tarde otro distinto, la app te avisa y solo lo abre después de que confíes en el certificado nuevo.

## El teléfono en la página Instancias {#instances}

El teléfono tiene su propia tarjeta en la página Instancias de cada servidor del grupo, marcada como app de Android y con el nombre que le diste al teléfono. No tiene marcador porque no copia nada. **Eliminar** la quita de la página y termina su sesión al instante, igual que desactivar **Consultar esta instancia** en **Supervisión** dentro de sus detalles. El teléfono sigue conociendo las palabras, así que vuelve a aparecer cuando se abre su app, pero desactivado, y no recibe sesión hasta que alguien lo active. Si pierdes un teléfono, elimina su tarjeta en cada servidor, o deja que cada instancia use **Salir del grupo** y empareja de nuevo con palabras nuevas.

Un teléfono emparejado antes de la 10.0.0 empieza a firmar sus llamadas en su primera visita tras la actualización, y cada servidor se queda con la primera clave que recibe del teléfono. Si otra persona que conoce las palabras del grupo llega antes mientras el teléfono está sin conexión, ese servidor rechaza el teléfono desde ese momento y la app ya no puede abrirlo por el repetidor. Para arreglarlo, inicia sesión en ese servidor en un navegador, elige **Olvidar la clave** en la tarjeta del teléfono de la página Instancias y luego **Confirmar olvido**, y abre la app otra vez. El servidor toma la clave propia del teléfono en su siguiente llamada. Si el teléfono vuelve a ser rechazado, otra persona tiene las palabras: deja que cada instancia use **Salir del grupo** y empareja de nuevo con palabras nuevas, como con un teléfono perdido.

## Nodos {#nodes}

Los [nodos](nodes.md) se gestionan en la interfaz web. La sesión de un teléfono emparejado no llega a ellos, así que la app no muestra tarjetas de nodo en la página Instancias, ni la tarjeta **Nodos** en el resumen, ni secciones de nodo en **Copias de seguridad**, y **Mostrar frase** en la ventana **Añadir** responde que hace falta iniciar sesión en el propio servidor. Abre el servidor en un navegador e inicia sesión con la contraseña para añadir un nodo, cambiar adónde van sus copias o restaurar uno de sus elementos.

## Ajustes {#settings}

El engranaje junto al signo más abre los ajustes de la app:

- el idioma y el nombre que muestra el teléfono en la página Instancias (vacío significa el modelo del teléfono),
- el aspecto, que sigue al primer servidor de la lista hasta que pongas el tuyo, y las animaciones, que tienen su propio ajuste,
- la tarjeta Versión, que nombra la tienda de la que llegan las actualizaciones (Google Play, F-Droid o GitHub Releases) y abre las notas de esta versión en **Novedades**, y la tarjeta Componentes,
- un informe para copiar cuando comuniques un problema. No contiene ninguna dirección, nombre ni frase,
- la tarjeta Acerca de con la política de privacidad,
- **Quitar todos los servidores**, que quita todos los servidores de la app y sale del grupo. Cada servidor al que el teléfono aún llega lo elimina de su página Instancias.

## Descargas y subidas {#files}

La sesión de un teléfono emparejado guarda un solo tipo de archivo: un volcado de base de datos se descarga en la carpeta Descargas del teléfono cuando la app abre el servidor en su propia dirección. Para todo lo demás, primero inicia sesión con la contraseña en la propia dirección del servidor. Tras iniciar sesión así, las exportaciones, los kits de recuperación y los ZIP de Flash van a la carpeta Descargas del teléfono, como desde un navegador, e importar ajustes abre el selector de archivos del teléfono. Por el repetidor no se guarda ningún archivo.

## En una pantalla táctil {#touch}

Bajo un dedo nada se resalta al pasar por encima, así que un control se atenúa mientras lo mantienes pulsado, y un botón con el logotipo de una marca se ilumina con el color de la marca hasta que levantas el dedo. Una pulsación larga en un botón cuenta como un toque lento y no abre ningún menú de enlaces. Un toque en un botón en gris muestra por qué está en gris, hasta que toques en otro sitio.

## En un navegador {#browser}

Chrome y Edge pueden instalar la interfaz web de BombVault como una app en su propia ventana, en el teléfono igual que en el ordenador. No se guarda nada en caché, así que una actualización se ve al instante.

## Privacidad {#privacy}

La app no tiene cuentas, ni publicidad, ni analíticas, y no ejecuta nada en segundo plano. Su [política de privacidad](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) enumera lo que guarda y lo que envía y adónde.
