package bombvault.halleluja.design

import org.junit.Assert.assertEquals
import org.junit.Test

class ServersTest {
    @Test
    fun theServersSavedByAddressAloneGoAndAreNamed() {
        val member = Server("a", "Parents", "", null, "m1")
        val memberAtHome = Server("b", "Tower", "https://tower.lan:3443/", null, "m2")
        val office = Server("c", "Office", "https://192.168.1.10:3443/", null)
        val nas = Server("d", "NAS", "http://10.8.0.2:3080/", "AB:CD")

        val (kept, gone) = withoutAddressOnly(listOf(member, office, memberAtHome, nas))

        assertEquals(listOf(member, memberAtHome), kept)
        assertEquals(listOf("Office", "NAS"), gone)
    }

    @Test
    fun aGroupOnlyListStaysAsItIs() {
        val list = listOf(Server("a", "Parents", "", null, "m1"))

        assertEquals(list to emptyList<String>(), withoutAddressOnly(list))
    }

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
