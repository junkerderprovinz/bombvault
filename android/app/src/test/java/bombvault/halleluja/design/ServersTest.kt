package bombvault.halleluja.design

import org.junit.Assert.assertEquals
import org.junit.Test

class ServersTest {
    @Test
    fun aMergeAddsWhatIsNewAndKeepsWhatIsThere() {
        val here = listOf(Server("a", "Tower", "https://tower.lan:3443/", null, "m1"))
        val file = listOf(
            Server("x", "Tower", "https://tower.lan:3443/", "AB:CD", "m1"),
            Server("b", "Office", "https://192.168.1.10:3443/", "EF:01"),
        )

        val merged = mergeServers(here, file)

        assertEquals(listOf("a", "b"), merged.map { it.id })
        assertEquals("AB:CD", merged.first().pin)
    }

    @Test
    fun aMergeKeepsAPinAlreadyTrusted() {
        val here = listOf(Server("a", "Office", "https://192.168.1.10:3443/", "11:11"))
        val file = listOf(Server("a", "Office", "https://192.168.1.10:3443/", "22:22"))

        assertEquals("11:11", mergeServers(here, file).single().pin)
    }
}
