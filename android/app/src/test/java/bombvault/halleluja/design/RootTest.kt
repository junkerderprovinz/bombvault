package bombvault.halleluja.design

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class RootTest {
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

    private fun ask(vararg answers: Pair<String, SuAnswer>): (String) -> SuAnswer {
        val table = answers.toMap()
        return { table[it] ?: SuAnswer.Missing }
    }

    @Test
    fun plainSuIsTriedFirstAndRememberedWhenItGrants() {
        val asked = mutableListOf<String>()
        val found = findSu(null) { asked.add(it); SuAnswer.Said(true, "uid=0(root)") }
        assertEquals(RootState.Granted, found.state)
        assertEquals("su", found.command)
        assertEquals(listOf("su"), asked)
    }

    @Test
    fun aRememberedSuGoesBeforeTheOthers() {
        assertEquals("/data/adb/ksu/bin/su", suOrder("/data/adb/ksu/bin/su").first())
        assertEquals(1, suOrder("/data/adb/ksu/bin/su").count { it == "/data/adb/ksu/bin/su" })
        assertEquals("su", suOrder(null).first())
        assertTrue(suOrder(null).containsAll(listOf("/system/bin/su", "/system/xbin/su", "/sbin/su", "/debug_ramdisk/su", "/data/adb/ksu/bin/su", "/data/adb/ap/bin/su", "/su/bin/su")))
    }

    @Test
    fun anAbsoluteSuIsUsedWhenThePathHasNone() {
        val found = findSu(null, ask("/data/adb/ap/bin/su" to SuAnswer.Said(true, "uid=0(root) gid=0(root)")))
        assertEquals(RootState.Granted, found.state)
        assertEquals("/data/adb/ap/bin/su", found.command)
    }

    @Test
    fun noSuAnywhereIsAbsent() {
        val found = findSu(null, ask())
        assertEquals(RootState.Absent, found.state)
        assertNull(found.command)
    }

    @Test
    fun aSuThatRefusesIsDeniedButTheNextOneMayStillGrant() {
        val refusing = ask("su" to SuAnswer.Said(true, "su: permission denied"), "/system/xbin/su" to SuAnswer.Said(true, "uid=0(root)"))
        val found = findSu(null, refusing)
        assertEquals(RootState.Granted, found.state)
        assertEquals("/system/xbin/su", found.command)
        assertEquals(RootState.Denied, findSu(null, ask("su" to SuAnswer.Said(true, "su: permission denied"))).state)
    }

    @Test
    fun aPromptNobodyAnsweredStopsTheSearch() {
        val asked = mutableListOf<String>()
        val found = findSu(null) { asked.add(it); SuAnswer.Said(false, "") }
        assertEquals(RootState.Denied, found.state)
        assertEquals(listOf("su"), asked)
    }
}
