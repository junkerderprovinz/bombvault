package bombvault.halleluja.design

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException
import java.net.SocketTimeoutException
import java.util.Base64

class RelayTest {
    private val keys = GroupKeys(ByteArray(16) { 0x7f })
    private val fake = FakeRelay(readTimeoutMs = 1_500)
    private val served = FakeRelay(readTimeoutMs = 1_500)
    private val phone = Relay(fake.url, keys, MemberKey(ByteArray(32) { 5 }), "phone", callTimeoutMs = 300) {}
    private val nas = GroupInstance("nas1", 1)

    @After
    fun tearDown() {
        phone.stop()
        fake.close()
        served.close()
    }

    private fun challenge() = fake.send("challenge", JSONObject().put("nonce", Base64.getEncoder().encodeToString(ByteArray(32))))

    private fun connect() {
        phone.start()
        fake.accept()
        assertEquals("hello", fake.greet())
        val connected = System.currentTimeMillis() + 5_000
        while (!phone.connected && System.currentTimeMillis() < connected) Thread.sleep(10)
        assertTrue(phone.connected)
    }

    /** Connects the phone and has it follow the served relay, where nas is. */
    private fun follow() {
        connect()
        phone.follow(served.url)
        served.accept()
        assertEquals("hello", served.greet())
        served.announce(keys, nas)
        assertTrue(runBlocking { phone.reaches(nas.id) })
    }

    @Test
    fun aCallNobodyAnswersFailsLikeALostConnection() {
        connect()

        assertThrows(IOException::class.java) { runBlocking { phone.call("instance", "GET", "/api/group/peer/hello") } }
        assertEquals("proxy-request", fake.next())
    }

    @Test
    fun aRelayStoppedWhileConnectingNeverSaysHello() {
        phone.start()
        fake.accept()
        phone.stop()
        challenge()
        assertEquals("close", fake.next())
    }

    @Test
    fun theServedRelayToFollowIsTheOneOfTheLowestInstance() {
        val a = "wss://a.example.org/relay/connect"
        val b = "wss://b.example.org/relay/connect"
        assertEquals(a, Relay.servedChoice(mapOf("bb" to b, "aa" to a)))
        assertEquals(b, Relay.servedChoice(mapOf("aa" to "", "bb" to b)))
        assertNull(Relay.servedChoice(emptyMap()))
    }

    @Test
    fun aRelayWrittenAnotherWayIsTheSameRelay() {
        assertTrue(Relay.sameRelay("https://Tower.example.org", "wss://tower.example.org/relay/connect"))
        assertFalse(Relay.sameRelay("https://tower.example.org", "https://cellar.example.org"))
    }

    @Test
    fun theConfiguredRelayIsNotDialedTwice() {
        connect()
        phone.follow(fake.url.removeSuffix("/relay/connect"))
        assertThrows(SocketTimeoutException::class.java) { fake.accept() }
    }

    @Test
    fun theFollowedRelayCarriesACallFirstAndTheConfiguredOneOnceItIsGone() {
        follow()
        runBlocking {
            val first = async(Dispatchers.IO) { phone.call(nas.id, "GET", "/api/group/peer/activity") }
            served.serve(keys, nas) { "served" }
            assertEquals("served", String(first.await().body))

            served.close()
            val second = async(Dispatchers.IO) { phone.call(nas.id, "GET", "/api/group/peer/activity") }
            fake.serve(keys, nas) { "configured" }
            assertEquals("configured", String(second.await().body))
        }
    }

    @Test
    fun aChangeLostOnTheFollowedRelayIsNotMadeAgain() {
        follow()
        runBlocking {
            val change = async(Dispatchers.IO) { runCatching { phone.call(nas.id, "POST", "/api/group/peer/run/nightly") } }
            assertEquals("proxy-request", served.next())
            served.close()
            assertTrue(change.await().exceptionOrNull() is IOException)
        }
        assertThrows(SocketTimeoutException::class.java) { fake.frame() }
    }

    @Test
    fun followingNoneHangsUpOnTheServedRelay() {
        follow()
        phone.follow(null)
        assertEquals("close", served.next())
    }
}
