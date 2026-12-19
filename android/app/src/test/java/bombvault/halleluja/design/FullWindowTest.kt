package bombvault.halleluja.design

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class FullWindowTest {
    private val home = Server("a", "Home", "https://bv.lan:8443", null, member = "bv-home")
    private val lone = Server("b", "Lone", "https://lone.example", null)

    @Test
    fun theOwnAddressOpensAtItsRoot() {
        assertEquals("https://bv.lan:8443/", windowStart(home, Way.Direct))
    }

    @Test
    fun theRelayOpensAtTheMembersRelayOrigin() {
        assertEquals(relayOrigin("bv-home") + "/", windowStart(home, Way.Relay))
    }

    @Test
    fun noWayAndNoMemberGiveNoAddress() {
        assertNull(windowStart(home, Way.None))
        assertNull(windowStart(lone, Way.Relay))
    }

    @Test
    fun theWindowStaysOnItsServersOrigin() {
        val start = "https://bv.lan:8443/"
        assertTrue(windowStays("https://bv.lan:8443/api/jobs?x=1", start))
        assertFalse(windowStays("https://bv.lan:9443/", start))
        assertFalse(windowStays("https://github.com/junkerderprovinz", start))
        assertFalse(windowStays("http://bv.lan:8443/", start))
    }

    @Test
    fun aHostThatOnlyStartsLikeTheServerLeaves() {
        assertFalse(windowStays("https://bv.lan.evil.example/", "https://bv.lan/"))
        assertFalse(windowStays("https://bv.lan@evil.example/", "https://bv.lan/"))
    }

    @Test
    fun otherSchemesAndBrokenAddressesLeave() {
        val start = "https://bv.lan/"
        assertFalse(windowStays("mailto:me@example.org", start))
        assertFalse(windowStays("file:///sdcard/x", start))
        assertFalse(windowStays("javascript:alert(1)", start))
        assertFalse(windowStays("https://bv.lan:abc/", start))
    }

    @Test
    fun theRelayOriginOfTheMemberStays() {
        val start = relayOrigin("bv-home") + "/"
        assertTrue(windowStays(relayOrigin("bv-home") + "/api/progress", start))
        assertFalse(windowStays(relayOrigin("other") + "/", start))
    }

    @Test
    fun aLoggedAddressKeepsNeitherLoginNorQuery() {
        assertEquals("https://bv.lan:8443/api/x", windowLogged("https://user:secret@bv.lan:8443/api/x?token=abc#frag"))
        assertEquals("(not an address)", windowLogged("::not a url::"))
    }

    @Test
    fun aServerWithoutGroupGoesDirect() = runBlocking {
        assertEquals(Way.Direct, windowWay(lone, known = null, direct = { false }, relay = { false }))
    }

    @Test
    fun theRelayTakesOverWhenTheOwnAddressIsSilent() = runBlocking {
        val silent = CompletableDeferred<Boolean>()
        val way = withTimeout(2000) { windowWay(home, known = null, direct = { silent.await() }, relay = { true }, headStart = 50) }
        assertEquals(Way.Relay, way)
    }

    @Test
    fun anOwnAddressKnownToBeAwaySkipsTheOwnAddress() = runBlocking {
        val way = withTimeout(2000) { windowWay(home, known = false, direct = { error("not asked") }, relay = { true }) }
        assertEquals(Way.Relay, way)
    }

    @Test
    fun neitherWayAnsweringGivesNone() = runBlocking {
        assertEquals(Way.None, windowWay(home, known = null, direct = { false }, relay = { false }))
    }

    @Test
    fun theOwnAddressWinsWhenItAnswersInTime() = runBlocking {
        assertEquals(Way.Direct, windowWay(home, known = null, direct = { true }, relay = { true }, headStart = 1000))
    }

    private val activity by lazy { File("src/main/java/bombvault/halleluja/design/WindowActivity.kt").readText() }

    @Test
    fun theWindowIsAnActivityOfItsOwnThatOthersCannotStart() {
        val manifest = File("src/main/AndroidManifest.xml").readText()
        val tag = Regex("<activity[^>]*\\.WindowActivity\"[^>]*>").find(manifest)?.value ?: error("WindowActivity is not declared")
        assertTrue(tag.contains("android:exported=\"false\""))
    }

    @Test
    fun theWindowWritesNothingToTheLog() {
        assertFalse(activity.contains("Log."))
        assertFalse(activity.contains("println"))
    }

    @Test
    fun theWindowTurnsFileAccessOff() {
        assertTrue(activity.contains("allowFileAccess = false"))
        assertTrue(activity.contains("allowContentAccess = false"))
        assertTrue(activity.contains("javaScriptEnabled = true"))
        assertTrue(activity.contains("setAcceptThirdPartyCookies(web, false)"))
    }
}
