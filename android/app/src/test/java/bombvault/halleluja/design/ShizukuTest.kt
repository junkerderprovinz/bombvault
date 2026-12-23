package bombvault.halleluja.design

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class ShizukuTest {
    @get:Rule
    val folder = TemporaryFolder()

    /** Answers by the first matching prefix and keeps every command it was given. */
    private class FakeShell(private val answers: Map<String, ShellResult> = emptyMap()) : Shell {
        val commands = mutableListOf<String>()
        val inputs = mutableListOf<File?>()

        override fun run(args: List<String>, input: File?): ShellResult {
            val line = args.joinToString(" ")
            commands.add(line)
            inputs.add(input)
            return answers.entries.firstOrNull { line.startsWith(it.key) }?.value ?: ShellResult(0, "")
        }
    }

    private fun request(vararg names: String): InstallRequest {
        val files = names.map { File(folder.root, it).apply { writeText("apk-bytes") } }
        return InstallRequest("org.example.notes", folder.root, files)
    }

    private val created = "/system/bin/pm install-create" to ShellResult(0, "Success: created install session [4711]")
    private val committed = "/system/bin/pm install-commit" to ShellResult(0, "Success")

    @Test
    fun shizukuIsReadyOnlyWhenItRunsAndTheAppMayUseIt() {
        assertEquals(ShizukuState.Ready, shizukuState(installed = true, running = true, granted = true))
        assertEquals(ShizukuState.NeedsPermission, shizukuState(installed = true, running = true, granted = false))
        assertEquals(ShizukuState.Stopped, shizukuState(installed = true, running = false, granted = false))
        assertEquals(ShizukuState.Missing, shizukuState(installed = false, running = false, granted = false))
    }

    @Test
    fun aRunningShizukuCountsAsInstalledEvenWhenItsManagerIsHidden() {
        assertEquals(ShizukuState.NeedsPermission, shizukuState(installed = false, running = true, granted = false))
    }

    private fun app(edition: ShizukuEdition, label: String = "Shizuku", packageName: String = edition.packageName, opens: Boolean = true) =
        ShizukuApp(packageName, label, edition.certificate, opens)

    private val selfBuilt = ShizukuApp(ShizukuEdition.Original.packageName, "My Shizuku", null, opens = true)
    private val compatHub = app(ShizukuEdition.Plus, "Shizuku+ Compat Hub", ShizukuEdition.Original.packageName, opens = false)

    @Test
    fun theSigningKeyTellsApartWhatSharesOnePackageName() {
        for (edition in listOf(ShizukuEdition.Next, ShizukuEdition.SkyBoy, ShizukuEdition.Original)) {
            assertEquals(ShizukuEdition.Original.packageName, edition.packageName)
            assertEquals(edition, app(edition).edition)
        }
    }

    @Test
    fun aPackageNameOfItsOwnIsEnoughToKnowAnEdition() {
        assertEquals(ShizukuEdition.Shevery, ShizukuApp("com.hamondev.shevery", "Shevery", null, opens = true).edition)
        assertEquals(ShizukuEdition.Plus, ShizukuApp("af.shizuku.plus.api", "Shizuku+", null, opens = true).edition)
    }

    @Test
    fun shizukuPlusIsKnownUnderTheSharedNameToo() {
        assertEquals(ShizukuEdition.Plus, app(ShizukuEdition.Plus, packageName = ShizukuEdition.Original.packageName).edition)
    }

    @Test
    fun aSelfBuiltForkIsInstalledWithoutBeingNamed() {
        val apps = shizukuApps(listOf(selfBuilt), null)
        assertEquals(emptySet<ShizukuEdition>(), apps.editions)
        assertEquals(null, apps.current)
        assertTrue(apps.unknown)
    }

    @Test
    fun theCompatHubIsNoEditionButKeepsTheSharedNameTaken() {
        val apps = shizukuApps(listOf(compatHub, app(ShizukuEdition.Plus)), null)
        assertEquals(setOf(ShizukuEdition.Plus), apps.editions)
        assertEquals(ShizukuEdition.Plus, apps.current)
        assertFalse(apps.unknown)
        assertEquals(compatHub, apps.blocking(ShizukuEdition.Next))
    }

    @Test
    fun oneOfThreeKeepsTheOtherTwoFromBeingInstalled() {
        val next = app(ShizukuEdition.Next)
        val apps = shizukuApps(listOf(next), null)
        assertEquals(next, apps.blocking(ShizukuEdition.SkyBoy))
        assertEquals(next, apps.blocking(ShizukuEdition.Original))
        assertEquals(null, apps.blocking(ShizukuEdition.Next))
        assertEquals(null, apps.blocking(ShizukuEdition.Shevery))
        assertEquals(null, apps.blocking(ShizukuEdition.Plus))
    }

    @Test
    fun ofSeveralEditionsOnlyTheOneKnownToRunIsCurrent() {
        val two = listOf(app(ShizukuEdition.Next), app(ShizukuEdition.Shevery))
        assertEquals(null, shizukuApps(two, null).current)
        assertEquals(ShizukuEdition.Shevery, shizukuApps(two, "com.hamondev.shevery").current)
        assertEquals(ShizukuEdition.Next, shizukuApps(two, ShizukuEdition.Next.packageName).current)
    }

    @Test
    fun aRunningForkWithoutANameLeavesTheOthersUnmarked() {
        val apps = shizukuApps(listOf(selfBuilt, app(ShizukuEdition.Shevery)), selfBuilt.packageName)
        assertEquals(null, apps.current)
    }

    @Test
    fun thePersonChoosesWhatToStartOnlyAmongListedEditions() {
        assertFalse(shizukuApps(listOf(app(ShizukuEdition.Next)), null).needsChoice)
        assertTrue(shizukuApps(listOf(app(ShizukuEdition.Next), app(ShizukuEdition.Shevery)), null).needsChoice)
        assertFalse(shizukuApps(listOf(selfBuilt, app(ShizukuEdition.Shevery), app(ShizukuEdition.Plus)), null).needsChoice)
    }

    @Test
    fun theServerIsKnownByTheApkItRunsFrom() {
        assertEquals("com.hamondev.shevery", shizukuPackageAt("/data/app/~~kT3w==/com.hamondev.shevery-9xQ==/base.apk"))
        assertEquals("moe.shizuku.privileged.api", shizukuPackageAt("/data/app/moe.shizuku.privileged.api-Zk1==/base.apk"))
        assertEquals(null, shizukuPackageAt("/data/local/tmp/shizuku.dex"))
        assertEquals(null, shizukuPackageAt(""))
    }

    @Test
    fun everySplitGoesIntoOneSessionThroughTheCommandInput() {
        val shell = FakeShell(mapOf(created, committed))
        val request = request("base.apk", "split_config.apk")
        assertTrue(installThroughShell(shell, request))
        assertEquals("/system/bin/pm install-create -r -d", shell.commands[0])
        assertEquals("/system/bin/pm install-write -S 9 4711 base.apk -", shell.commands[1])
        assertEquals("/system/bin/pm install-write -S 9 4711 split_config.apk -", shell.commands[2])
        assertEquals("/system/bin/pm install-commit 4711", shell.commands[3])
        assertEquals(request.files[0], shell.inputs[1])
    }

    @Test
    fun aFailedWriteAbandonsTheSessionAndReportsFailure() {
        val shell = FakeShell(mapOf(created, "/system/bin/pm install-write" to ShellResult(1, "Error")))
        assertFalse(installThroughShell(shell, request("base.apk")))
        assertEquals("/system/bin/pm install-abandon 4711", shell.commands.last())
    }

    @Test
    fun aSessionThatCannotBeCreatedFailsWithoutWritingAnything() {
        val shell = FakeShell(mapOf("/system/bin/pm install-create" to ShellResult(1, "Error: no")))
        assertFalse(installThroughShell(shell, request("base.apk")))
        assertEquals(1, shell.commands.size)
    }

    @Test
    fun aCommitThatDoesNotSayItWorkedIsAFailure() {
        val shell = FakeShell(mapOf(created, "/system/bin/pm install-commit" to ShellResult(0, "Failure [INSTALL_FAILED_VERSION_DOWNGRADE]")))
        assertFalse(installThroughShell(shell, request("base.apk")))
    }

    @Test
    fun onlyThePermissionsTheSystemAcceptsAreCounted() {
        val shell = FakeShell(mapOf("/system/bin/pm grant org.example.notes android.permission.RECORD_AUDIO" to ShellResult(255, "Exception")))
        val granted = grantThroughShell(shell, "org.example.notes", listOf("android.permission.CAMERA", "android.permission.RECORD_AUDIO"))
        assertEquals(1, granted)
        assertEquals(2, shell.commands.size)
    }
}
