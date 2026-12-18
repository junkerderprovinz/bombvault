package bombvault.halleluja.design

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class RootTest {
    @get:Rule
    val folder = TemporaryFolder()

    @Test
    fun uidZeroIsGranted() {
        assertEquals(RootState.Granted, parseRootProbe(true, "uid=0(root) gid=0(root) groups=0(root)"))
    }

    @Test
    fun anotherUserIsDenied() {
        assertEquals(RootState.Denied, parseRootProbe(true, "uid=2000(shell) gid=2000(shell)"))
        assertEquals(RootState.Denied, parseRootProbe(true, "su: permission denied"))
    }

    @Test
    fun aManagerNobodyAnsweredCountsAsDenied() {
        assertEquals(RootState.Denied, parseRootProbe(false, ""))
        assertEquals(RootState.Denied, parseRootProbe(false, "uid=0(root)"))
    }

    @Test
    fun suIsFoundInAFolderOfThePath() {
        val bin = folder.newFolder("bin")
        val other = folder.newFolder("other")
        File(bin, "su").apply { writeText("#!/bin/sh\n") }.setExecutable(true)
        assertTrue(suOnPath("${other.path}:${bin.path}"))
        assertFalse(suOnPath(other.path))
        assertFalse(suOnPath(""))
    }
}
