package bombvault.halleluja.design

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File
import java.util.concurrent.TimeUnit

class EngineEnvTest {
    private fun setup(root: Boolean = false, records: String? = null, user: File? = null, dirs: List<String> = listOf("/system/etc/security/cacerts")) = EngineSetup(
        packageName = "org.example.vault",
        dataDir = File("/data/app/bombvault"),
        port = 40123,
        appKey = "ab".repeat(32),
        libDir = File("/data/app/lib/arm64"),
        apk = "/data/app/base.apk",
        storage = "/storage/emulated/0",
        root = root,
        records = records,
        timeZone = "Europe/Berlin",
        home = File("/data/app/engine"),
        tmp = File("/data/app/cache"),
        dnsFile = File("/data/app/engine/nameservers"),
        userCertificates = user,
        certificateDirs = dirs,
    )

    @Test
    fun theEngineGetsEverythingTheContractNames() {
        val env = engineEnvironment(setup())
        assertEquals("full", env["MODE"])
        assertEquals("android", env["PLATFORM"])
        assertEquals("127.0.0.1", env["BIND_HOST"])
        assertEquals("40123", env["PORT"])
        assertEquals("true", env["HTTP_ONLY"])
        assertEquals("ab".repeat(32), env["APP_KEY"])
        assertEquals(File("/data/app/bombvault").absolutePath, env["DATA_DIR"])
        assertEquals(File("/data/app/lib/arm64/librestic.so").absolutePath, env["RESTIC_BINARY"])
        assertEquals(File("/data/app/lib/arm64/librclone.so").absolutePath, env["RCLONE_BINARY"])
        assertEquals("/storage/emulated/0", env["PHONE_STORAGE"])
        assertEquals("org.example.vault", env["ANDROID_PACKAGE"])
        assertEquals("/data/app/base.apk", env["PHONE_APK"])
        assertEquals("Europe/Berlin", env["TZ"])
        assertEquals(File("/data/app/engine/nameservers").absolutePath, env["ANDROID_DNS_FILE"])
    }

    @Test
    fun rootIsAnnouncedOnlyWhenItIsOn() {
        assertNull(engineEnvironment(setup(root = false))["PHONE_ROOT"])
        assertEquals("1", engineEnvironment(setup(root = true))["PHONE_ROOT"])
    }

    @Test
    fun theSocketForTheRecordsIsNamedOnlyWhenTheAppServesOne() {
        assertNull(engineEnvironment(setup())["PHONE_RECORDS"])
        assertEquals("org.example.vault.records", engineEnvironment(setup(records = "org.example.vault.records"))["PHONE_RECORDS"])
    }

    @Test
    fun theVariablesOfAndroidItselfStayAsTheyAre() {
        val system = setOf("ANDROID_ROOT", "ANDROID_DATA", "ANDROID_STORAGE", "ANDROID_ASSETS", "EXTERNAL_STORAGE", "BOOTCLASSPATH")
        assertEquals(emptySet<String>(), engineEnvironment(setup(root = true)).keys intersect system)
    }

    @Test
    fun certificatesComeFromTheDirectoriesThatExist() {
        val env = engineEnvironment(setup(dirs = listOf("/a", "/b")))
        assertEquals("/a:/b", env["SSL_CERT_DIR"])
        assertFalse(engineEnvironment(setup(dirs = emptyList())).containsKey("SSL_CERT_DIR"))
    }

    @Test
    fun installedAuthoritiesAreNamedOnlyWhenThereAreSome() {
        assertNull(engineEnvironment(setup())["SSL_CERT_FILE"])
        val env = engineEnvironment(setup(user = File("/data/app/engine/user-cas.pem")))
        assertEquals(File("/data/app/engine/user-cas.pem").absolutePath, env["SSL_CERT_FILE"])
    }

    @Test
    fun theRootScriptExportsEachVariableAndWatchesItsInput() {
        val script = suScript(mapOf("A" to "1", "B" to "it's"), "/lib/libbombvault.so", "/data/bv")
        val lines = script.lines()
        assertEquals("{", lines[0])
        assertEquals("export A='1'", lines[1])
        assertEquals("export B='it'\\''s'", lines[2])
        assertTrue(script.contains("cd '/data/bv'\n"))
        assertTrue(script.contains("\$ns '/lib/libbombvault.so' &\n"))
        assertTrue(script.contains("cat <&3"))
        assertTrue(script.endsWith("wait \$engine\nexit \$?\n}\n"))
    }

    @Test
    fun theRootScriptEndsWithTheEngineWhileItsInputStaysOpen() {
        val engine = File.createTempFile("engine", ".sh").apply {
            writeText("#!/bin/sh\nexit 3\n")
            setExecutable(true)
        }
        val unix = { f: File -> f.absolutePath.replace('\\', '/') }
        val shell = ProcessBuilder("sh").redirectErrorStream(true).start()
        try {
            shell.outputStream.write(suScript(emptyMap(), unix(engine), unix(engine.parentFile!!)).toByteArray())
            shell.outputStream.flush()
            assertTrue(shell.waitFor(10, TimeUnit.SECONDS))
            assertEquals(3, shell.exitValue())
        } finally {
            shell.destroyForcibly()
            engine.delete()
        }
    }

    @Test
    fun theRootScriptEntersTheInitMountNamespaceWhenItCan() {
        val script = suScript(emptyMap(), "/lib/libbombvault.so", "/data/bv")
        val probe = script.indexOf("if nsenter -t 1 -m -- true >/dev/null 2>&1; then ns='nsenter -t 1 -m --'; fi\n")
        assertTrue(probe >= 0)
        assertTrue(script.contains("ns=\n"))
        assertTrue(script.indexOf("ns=\n") < probe)
        assertTrue(probe < script.indexOf("\$ns '/lib/libbombvault.so' &"))
    }

    @Test
    fun aKeyIsSixtyFourLowercaseHexCharacters() {
        val key = RecoveryKey(newSecret()).hex
        assertTrue(Regex("[0-9a-f]{64}").matches(key))
        assertEquals("000fff", toHex(byteArrayOf(0, 15, -1)))
    }

    @Test
    fun onlyTheAppsOwnToolsCountAsARun() {
        assertTrue(isTool("/data/app/lib/arm64/librestic.so\u0000backup\u0000/x"))
        assertTrue(isTool("librclone.so\u0000serve"))
        assertFalse(isTool("/system/bin/tar\u0000-cf"))
        assertFalse(isTool(""))
    }
}
