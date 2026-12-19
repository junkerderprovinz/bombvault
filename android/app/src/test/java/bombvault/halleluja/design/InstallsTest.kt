package bombvault.halleluja.design

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class InstallsTest {
    @get:Rule
    val root = TemporaryFolder()

    private fun request(pkg: String, files: List<String>, write: List<String> = files, named: String = pkg): File {
        val folder = File(root.root, pkg).apply { mkdirs() }
        write.forEach { File(folder, it).writeText("apk") }
        File(folder, "request.json").writeText(
            """{"package":"$named","label":"Notes","files":[${files.joinToString(",") { "\"$it\"" }}]}""",
        )
        return folder
    }

    @Test
    fun aRequestListsTheApksOfOneApp() {
        val read = readInstallRequest(request("org.example.notes", listOf("base.apk", "split_config.apk")))
        assertNotNull(read)
        assertEquals("org.example.notes", read!!.packageName)
        assertEquals(listOf("base.apk", "split_config.apk"), read.files.map { it.name })
    }

    private fun grantRequest(pkg: String, files: List<String>, grants: String): File {
        val folder = File(root.root, pkg).apply { mkdirs() }
        files.forEach { File(folder, it).writeText("apk") }
        File(folder, "request.json").writeText(
            """{"package":"$pkg","files":[${files.joinToString(",") { "\"$it\"" }}],"grants":$grants}""",
        )
        return folder
    }

    @Test
    fun aRequestCanAskForPermissionsToBeGranted() {
        val read = readInstallRequest(grantRequest("org.example.notes", listOf("base.apk"), "[\"android.permission.CAMERA\"]"))
        assertEquals(listOf("android.permission.CAMERA"), read!!.grants)
    }

    @Test
    fun aRequestOfPermissionsAloneNeedsNoApk() {
        val read = readInstallRequest(grantRequest("org.example.notes", emptyList(), "[\"android.permission.CAMERA\"]"))
        assertEquals(emptyList<String>(), read!!.files.map { it.name })
    }

    @Test
    fun aRequestWithNeitherApksNorPermissionsIsRefused() {
        assertNull(readInstallRequest(grantRequest("org.example.notes", emptyList(), "null")))
    }

    @Test
    fun aPermissionThatIsNoNameIsRefused() {
        assertNull(readInstallRequest(grantRequest("org.example.notes", listOf("base.apk"), "[\"CAMERA; reboot\"]")))
    }

    @Test
    fun aFolderWithoutARequestIsStillBeingWritten() {
        File(root.root, "org.example.notes").mkdirs()
        File(root.root, "org.example.notes/base.apk").writeText("apk")
        assertEquals(emptyList<String>(), pendingInstalls(root.root).map { it.packageName })
    }

    @Test
    fun aRequestThatNamesAFileOutsideItsFolderIsRefused() {
        assertNull(readInstallRequest(request("org.example.notes", listOf("../evil.apk"), write = emptyList())))
    }

    @Test
    fun aRequestForAFileThatIsNotThereIsRefused() {
        assertNull(readInstallRequest(request("org.example.notes", listOf("base.apk"), write = emptyList())))
    }

    @Test
    fun aRequestForAnotherPackageThanItsFolderIsRefused() {
        assertNull(readInstallRequest(request("org.example.notes", listOf("base.apk"), named = "org.example.other")))
    }

    @Test
    fun fileNamesThatAreNoApkAreRefused() {
        assertNull(readInstallRequest(request("org.example.notes", listOf("base.sh"))))
    }

    @Test
    fun everyWaitingAppIsListedByName() {
        request("org.example.b", listOf("base.apk"))
        request("org.example.a", listOf("base.apk"))
        assertEquals(listOf("org.example.a", "org.example.b"), pendingInstalls(root.root).map { it.packageName })
    }
}
