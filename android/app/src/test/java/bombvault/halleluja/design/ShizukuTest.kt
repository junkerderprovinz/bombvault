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

    @Test
    fun aForkWithItsOwnPackageNameIsFound() {
        assertEquals("af.shizuku.plus.api", shizukuManager { it == "af.shizuku.plus.api" })
        assertEquals("com.hamondev.shevery", shizukuManager { it == "com.hamondev.shevery" })
    }

    @Test
    fun noShizukuIsFoundOnAPhoneWithoutOne() {
        assertEquals(null, shizukuManager { false })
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
