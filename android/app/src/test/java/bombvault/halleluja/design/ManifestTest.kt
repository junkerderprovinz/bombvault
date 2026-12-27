package bombvault.halleluja.design

import bombvault.halleluja.design.model.PhoneRecord
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class ManifestTest {
    private val manifest = File("src/main/AndroidManifest.xml").readText()
    private val sources = File("src/main/java").walk().filter { it.extension == "kt" }.map { it.readText() }.joinToString("\n")

    // Android refuses these calls with a SecurityException, which kills the
    // process, when the manifest does not ask for the permission behind them.
    private val needs = mapOf(
        "newWakeLock(" to "android.permission.WAKE_LOCK",
        "startForeground(" to "android.permission.FOREGROUND_SERVICE",
        "registerDefaultNetworkCallback(" to "android.permission.ACCESS_NETWORK_STATE",
        "canRequestPackageInstalls(" to "android.permission.REQUEST_INSTALL_PACKAGES",
    )

    @Test
    fun manifestDeclaresEveryPermissionTheCodeNeeds() {
        for ((call, permission) in needs) {
            if (call !in sources) continue
            assertTrue("$call needs $permission", "android:name=\"$permission\"" in manifest)
        }
    }

    @Test
    fun everyShizukuEditionIsVisibleToTheApp() {
        val queries = manifest.substringAfter("<queries>").substringBefore("</queries>")
        for (edition in ShizukuEdition.entries) assertTrue(edition.name, "android:name=\"${edition.packageName}\"" in queries)
    }

    @Test
    fun everyPermissionBehindARecordIsAskedFor() {
        for (permission in PhoneRecord.entries.flatMap { it.permissions }) assertTrue(permission, "android:name=\"$permission\"" in manifest)
    }

    @Test
    fun theAppIsNoSmsAppUntilMessagesComeBack() {
        for (part in listOf("SmsReceiver", "PushReceiver", "SmsActivity", "ReplyService")) {
            val declared = manifest.substringAfter("android:name=\".$part\"").substringBefore(">")
            assertTrue(part, "android:enabled=\"false\"" in declared)
        }
    }

    @Test
    fun onlyTheSystemMayBindTheTile() {
        val tile = manifest.substringAfter("android:name=\".BackupTileService\"").substringBefore("</service>")
        assertTrue("android.permission.BIND_QUICK_SETTINGS_TILE" in tile)
        assertTrue("android.service.quicksettings.action.QS_TILE" in tile)
    }
}
