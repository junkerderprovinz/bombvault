package bombvault.halleluja.design

import java.io.File

/** What the engine process needs to know about the phone it runs on. */
internal class EngineSetup(
    val packageName: String,
    val dataDir: File,
    val port: Int,
    /** 64 lowercase hex characters. */
    val appKey: String,
    val libDir: File,
    /** The installed app itself, which holds the program that reaches messages, calls, contacts and calendars as root. */
    val apk: String,
    val storage: String,
    val root: Boolean,
    /** The socket where the app hands those over itself, or null when it does not. */
    val records: String?,
    val timeZone: String,
    val home: File,
    val tmp: File,
    val dnsFile: File,
    val userCertificates: File?,
    val certificateDirs: List<String>,
)

/**
 * The environment of the engine and of the restic and rclone it starts. Go finds
 * no zoneinfo, resolv.conf or certificate store on Android, so each is handed
 * over here.
 */
internal fun engineEnvironment(setup: EngineSetup): Map<String, String> = buildMap {
    put("MODE", "full")
    put("PLATFORM", "android")
    put("DATA_DIR", setup.dataDir.absolutePath)
    put("BIND_HOST", "127.0.0.1")
    put("PORT", setup.port.toString())
    put("HTTP_ONLY", "true")
    put("APP_KEY", setup.appKey)
    put("RESTIC_BINARY", File(setup.libDir, "librestic.so").absolutePath)
    put("RCLONE_BINARY", File(setup.libDir, "librclone.so").absolutePath)
    put("PHONE_STORAGE", setup.storage)
    put("ANDROID_PACKAGE", setup.packageName)
    if (setup.root) put("PHONE_ROOT", "1")
    put("PHONE_APK", setup.apk)
    setup.records?.let { put("PHONE_RECORDS", it) }
    put("TZ", setup.timeZone)
    put("HOME", setup.home.absolutePath)
    put("TMPDIR", setup.tmp.absolutePath)
    put("ANDROID_DNS_FILE", setup.dnsFile.absolutePath)
    if (setup.certificateDirs.isNotEmpty()) put("SSL_CERT_DIR", setup.certificateDirs.joinToString(":"))
    setup.userCertificates?.let { put("SSL_CERT_FILE", it.absolutePath) }
}

/** Where Android keeps one PEM file per certificate authority, depending on its version. */
internal val CERTIFICATE_DIRS = listOf(
    "/system/etc/security/cacerts",
    "/apex/com.android.conscrypt/cacerts",
    "/etc/security/cacerts",
)

/**
 * The shell script that starts the engine as root. The variables go through su's
 * input and not its command line, which other processes can read. The engine
 * runs beside a reader of that input, so closing it ends the engine, also when
 * the app is killed. It starts in the init mount namespace where nsenter can
 * enter it, because root managers give an app a namespace of its own that
 * can lack /data/media or show a different /storage. All of it is one block,
 * which the shell reads whole: otherwise the reader takes the lines after it.
 */
internal fun suScript(env: Map<String, String>, command: String, dir: String): String =
    "{\n" +
        env.entries.joinToString("") { "export ${it.key}=${quote(it.value)}\n" } +
        "cd ${quote(dir)}\n" +
        "exec 3<&0\n" +
        "ns=\n" +
        "if nsenter -t 1 -m -- true >/dev/null 2>&1; then ns='nsenter -t 1 -m --'; fi\n" +
        "\$ns ${quote(command)} &\n" +
        "engine=\$!\n" +
        "( cat <&3 >/dev/null; kill -TERM \$engine 2>/dev/null ) &\n" +
        "wait \$engine\n" +
        "exit \$?\n" +
        "}\n"

private fun quote(value: String) = "'" + value.replace("'", "'\\''") + "'"
