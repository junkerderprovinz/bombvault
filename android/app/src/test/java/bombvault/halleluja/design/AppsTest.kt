package bombvault.halleluja.design

import org.json.JSONArray
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class AppsTest {
    @get:Rule
    val folder = TemporaryFolder()

    private fun row(name: String, system: Boolean = false) = AppRow(
        packageName = name,
        label = "Label of $name",
        versionName = "1.2.3",
        versionCode = 5_000_000_000L,
        uid = 10123,
        system = system,
        apks = listOf("/data/app/$name/base.apk", "/data/app/$name/split_config.apk"),
        dataDir = "/data/user/0/$name",
        deviceProtectedDataDir = "/data/user_de/0/$name",
        lastUpdateTime = 1_700_000_000_000L,
        firstInstallTime = 1_600_000_000_000L,
        minSdk = 26,
        installer = "com.android.vending",
    )

    @Test
    fun everyFieldOfTheContractIsThere() {
        val list = JSONArray(appsJson(listOf(row("org.example.app"))))
        val app = list.getJSONObject(0)
        assertEquals("org.example.app", app.getString("package"))
        assertEquals("Label of org.example.app", app.getString("label"))
        assertEquals("1.2.3", app.getString("versionName"))
        assertEquals(5_000_000_000L, app.getLong("versionCode"))
        assertEquals(10123, app.getInt("uid"))
        assertFalse(app.getBoolean("system"))
        assertEquals(2, app.getJSONArray("apks").length())
        assertEquals("/data/user/0/org.example.app", app.getString("dataDir"))
        assertEquals("/data/user_de/0/org.example.app", app.getString("deviceProtectedDataDir"))
        assertEquals("icons/org.example.app.png", app.getString("icon"))
    }

    @Test
    fun theInstallAndUpdateTimesAreInMilliseconds() {
        val app = JSONArray(appsJson(listOf(row("org.example.app")))).getJSONObject(0)
        assertEquals(1_700_000_000_000L, app.getLong("lastUpdateTime"))
        assertEquals(1_600_000_000_000L, app.getLong("firstInstallTime"))
    }

    @Test
    fun theListNamesWhatAnAppNeedsAndTheStoreItCameFrom() {
        val app = JSONArray(appsJson(listOf(row("org.example.app")))).getJSONObject(0)
        assertEquals(26, app.optInt("minSdk"))
        assertEquals("com.android.vending", app.optString("installer"))
    }

    @Test
    fun systemAppsAreMarked() {
        val list = JSONArray(appsJson(listOf(row("a"), row("b", system = true))))
        assertFalse(list.getJSONObject(0).getBoolean("system"))
        assertTrue(list.getJSONObject(1).getBoolean("system"))
    }

    @Test
    fun theFileIsReplacedInPlaceAndLeavesNoTemporaryOne() {
        val dir = File(folder.root, "android")
        writeApps(dir, listOf(row("first")))
        writeApps(dir, listOf(row("second"), row("third")))
        val list = JSONArray(File(dir, "apps.json").readText())
        assertEquals(2, list.length())
        assertEquals("second", list.getJSONObject(0).getString("package"))
        assertFalse(File(dir, "apps.json.new").exists())
    }

    @Test
    fun noAppsMakeAnEmptyList() {
        assertEquals("[]", appsJson(emptyList()))
    }
}
