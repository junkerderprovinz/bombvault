package bombvault.halleluja.design

import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException
import java.util.Base64

class RelayTest {
    private val fake = FakeRelay()
    private val phone = Relay(fake.url, GroupKeys(ByteArray(16) { 0x7f }), MemberKey(ByteArray(32) { 5 }), "phone", callTimeoutMs = 300) {}

    @After
    fun tearDown() {
        phone.stop()
        fake.close()
    }

    private fun challenge() = fake.send("challenge", JSONObject().put("nonce", Base64.getEncoder().encodeToString(ByteArray(32))))

    @Test
    fun aCallNobodyAnswersFailsLikeALostConnection() {
        phone.start()
        fake.accept()
        challenge()
        assertEquals("hello", fake.next())
        val connected = System.currentTimeMillis() + 5_000
        while (!phone.connected && System.currentTimeMillis() < connected) Thread.sleep(10)
        assertTrue(phone.connected)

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
}
