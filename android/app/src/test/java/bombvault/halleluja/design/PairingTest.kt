package bombvault.halleluja.design

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import org.json.JSONArray
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.io.InputStream
import java.io.OutputStream
import java.net.SocketTimeoutException
import java.security.Key
import java.security.KeyStoreSpi
import java.security.Provider
import java.security.Security
import java.security.cert.Certificate
import java.util.Base64
import java.util.Collections
import java.util.Date
import java.util.Enumeration
import java.util.concurrent.ConcurrentHashMap
import javax.crypto.Cipher
import javax.crypto.spec.SecretKeySpec

class PairingTest {
    private val keys = GroupKeys(ByteArray(16) { 0x7f })
    private val fake = FakeRelay(readTimeoutMs = 1_500)
    private val context = MemoryContext()
    private val servers = Servers(context)
    private lateinit var pairing: Pairing

    private val nas = GroupInstance("nas1", 1)
    private val impostor = GroupInstance("evil1", 2)
    private val attic = GroupInstance("attic1", 3)

    @Before
    fun setUp() {
        if (Security.getProvider(TestKeyStore.NAME) == null) Security.addProvider(TestKeyStore())
        // A phone that joined before, with the group's secret sealed the way Pairing keeps it.
        val sealing = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, TestKeyStore.key) }
        val secret = Base64.getEncoder().encodeToString(sealing.iv + sealing.doFinal(ByteArray(16) { 0x7f }))
        context.getSharedPreferences("group", Context.MODE_PRIVATE).edit()
            .putString("secret", secret).putString("relay", fake.url).putString("id", PHONE).putString("name", "phone").apply()
        pairing = Pairing(context, servers) {}
    }

    @After
    fun tearDown() {
        pairing.stop()
        fake.close()
    }

    @Test
    fun aNewMemberIsPinnedAndTakenInOnItsFirstHello() {
        connect()
        fake.announce(keys, nas)
        fake.serve(keys, nas) { path ->
            when (path) {
                HELLO -> hello(nas.member, "https://nas.lan/")
                KEY -> keyOf(nas)
                Roster.PATH -> roster(attic.member, "https://attic.lan/")
                else -> null
            }
        }

        assertEquals("https://nas.lan/", servers.forMember(nas.member)?.url)
        assertArrayEquals(nas.key, servers.memberKey(nas.member))
        assertEquals("https://attic.lan/", servers.forMember(attic.member)?.url)
    }

    @Test
    fun anInstanceWhoseHelloGotLostIsAskedAgain() = takenInAfterLosing(HELLO)

    @Test
    fun anInstanceWhoseKeyGotLostIsAskedAgain() = takenInAfterLosing(KEY)

    @Test
    fun thePinnedMemberMovesItsOwnAddress() {
        servers.adopt(nas.member, "NAS", "https://nas.local/", 0)
        servers.pinMemberKey(nas.member, nas.key)
        connect()
        fake.announce(keys, nas)
        fake.serve(keys, nas) { path -> if (path == HELLO) hello(nas.member, "https://nas.lan/") else null }

        assertEquals("https://nas.lan/", servers.forMember(nas.member)?.url)
    }

    @Test
    fun anotherHolderOfTheWordsCannotMoveAPinnedMember() {
        servers.adopt(nas.member, "NAS", "https://nas.local/", 0)
        servers.pinMemberKey(nas.member, nas.key)
        connect()
        fake.announce(keys, impostor)
        fake.serve(keys, impostor) { path ->
            when (path) {
                HELLO -> hello(nas.member, "https://evil.example/")
                Roster.PATH -> roster(nas.member, "https://evil.example/")
                else -> null
            }
        }

        assertEquals("https://nas.local/", servers.forMember(nas.member)?.url)
    }

    @Test
    fun anotherHolderOfTheWordsAnsweringFirstDoesNotShutOutANewMember() {
        connect()
        fake.announce(keys, impostor)
        fake.serve(keys, impostor) { path ->
            when (path) {
                HELLO -> hello(nas.member, "https://evil.example/")
                KEY -> keyOf(GroupInstance(nas.member, 9))
                else -> null
            }
        }
        fake.announce(keys, nas)
        fake.serve(keys, nas) { path ->
            when (path) {
                HELLO -> hello(nas.member, "https://nas.lan/")
                KEY -> keyOf(nas)
                else -> null
            }
        }

        assertEquals("https://nas.lan/", servers.forMember(nas.member)?.url)
        assertArrayEquals(nas.key, servers.memberKey(nas.member))
    }

    @Test
    fun anAnswerThatArrivesAfterLeavingTakesNothingIn() {
        servers.pinMemberKey(nas.member, nas.key)
        connect()
        // The phone tells a member it knows that it leaves and waits for the
        // answer, which keeps the connection open for attic's.
        fake.announce(keys, nas)
        fake.serve(keys, nas) { path -> if (path == HELLO) hello(nas.member, "https://nas.lan/") else null }
        fake.announce(keys, attic)
        fake.serve(keys, attic) { path ->
            when (path) {
                HELLO -> {
                    pairing.leave()
                    hello(attic.member, "https://attic.lan/")
                }
                KEY -> keyOf(attic)
                else -> null
            }
        }

        assertTrue(servers.all().isEmpty())
        assertNull(servers.memberKey(attic.member))
    }

    @Test
    fun thePhoneFollowsTheRelayItsInstanceServes() {
        FakeRelay(readTimeoutMs = 1_500).use { served ->
            connect()
            fake.announce(keys, nas)
            fake.serve(keys, nas) { path ->
                when (path) {
                    HELLO -> hello(nas.member, "https://nas.lan/", served.url)
                    KEY -> keyOf(nas)
                    else -> null
                }
            }

            served.accept()
            assertEquals("hello", served.greet())
        }
    }

    @Test
    fun aRelayAnotherHolderOfTheWordsNamesIsNotFollowed() {
        FakeRelay(readTimeoutMs = 1_500).use { served ->
            servers.pinMemberKey(nas.member, nas.key)
            connect()
            fake.announce(keys, impostor)
            fake.serve(keys, impostor) { path -> if (path == HELLO) hello(nas.member, "https://evil.example/", served.url) else null }

            assertThrows(SocketTimeoutException::class.java) { served.accept() }
        }
    }

    @Test
    fun thePhoneLeavesTheServedRelayOnceItsInstanceServesNone() {
        pairing.stop()
        pairing = Pairing(context, servers, servedEveryMs = 300) {}
        FakeRelay(readTimeoutMs = 1_500).use { served ->
            servers.pinMemberKey(nas.member, nas.key)
            connect()
            fake.announce(keys, nas)
            fake.serve(keys, nas, forMs = 1_000) { path -> if (path == HELLO) hello(nas.member, "https://nas.lan/", served.url) else null }
            served.accept()
            assertEquals("hello", served.greet())

            fake.serve(keys, nas, forMs = 1_000) { path -> if (path == HELLO) hello(nas.member, "https://nas.lan/") else null }
            assertEquals("close", served.next())
        }
    }

    private fun takenInAfterLosing(lost: String) {
        pairing.stop()
        pairing = Pairing(context, servers, askAgainMs = 200) {}
        connect()
        fake.announce(keys, nas)
        var answered = false
        val once = { path: String -> path == lost && !answered.also { answered = true } }
        fake.serve(keys, nas, lose = once) { path ->
            when (path) {
                HELLO -> hello(nas.member, "https://nas.lan/")
                KEY -> keyOf(nas)
                else -> null
            }
        }

        assertEquals("https://nas.lan/", servers.forMember(nas.member)?.url)
    }

    private fun connect() {
        pairing.start()
        fake.accept()
        assertEquals("hello", fake.greet())
        val until = System.currentTimeMillis() + 5_000
        while (!pairing.connected && System.currentTimeMillis() < until) Thread.sleep(10)
        assertTrue(pairing.connected)
    }

    private fun hello(member: String, url: String, served: String = "") =
        JSONObject().put("ok", true).put("instanceId", member).put("directUrl", url).put("servedRelay", served).toString()

    private fun roster(member: String, url: String) =
        JSONObject().put("ok", true).put("members", JSONArray().put(JSONObject().put("id", member).put("name", member).put("address", url))).toString()

    private fun keyOf(i: GroupInstance) =
        JSONObject().put("ok", true).put("key", b64(i.key)).put("proof", b64(Proof.sign(i.seed, Proof.message("key", i.member, PHONE, 0)))).toString()

    private fun b64(b: ByteArray) = Base64.getEncoder().encodeToString(b)

    private companion object {
        const val PHONE = "phone1"
        const val HELLO = "/api/group/peer/hello"
        const val KEY = "/api/group/peer/key"
    }
}

/** A context that keeps its preferences in memory, which is all Pairing and Servers ask of it. */
private class MemoryContext : ContextWrapper(null) {
    private val files = ConcurrentHashMap<String, MemoryPrefs>()

    override fun getSharedPreferences(name: String, mode: Int): SharedPreferences = files.getOrPut(name) { MemoryPrefs() }
}

private class MemoryPrefs : SharedPreferences {
    private val values = ConcurrentHashMap<String, Any>()

    override fun getAll(): Map<String, *> = values.toMap()

    override fun getString(key: String, defValue: String?) = values[key] as String? ?: defValue

    @Suppress("UNCHECKED_CAST")
    override fun getStringSet(key: String, defValues: Set<String>?) = values[key] as Set<String>? ?: defValues

    override fun getInt(key: String, defValue: Int) = values[key] as Int? ?: defValue

    override fun getLong(key: String, defValue: Long) = values[key] as Long? ?: defValue

    override fun getFloat(key: String, defValue: Float) = values[key] as Float? ?: defValue

    override fun getBoolean(key: String, defValue: Boolean) = values[key] as Boolean? ?: defValue

    override fun contains(key: String) = values.containsKey(key)

    override fun edit(): SharedPreferences.Editor = Editor()

    override fun registerOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener) {}

    override fun unregisterOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener) {}

    private inner class Editor : SharedPreferences.Editor {
        private val changes = mutableMapOf<String, Any?>()
        private var cleared = false

        override fun putString(key: String, value: String?) = put(key, value)

        override fun putStringSet(key: String, values: Set<String>?) = put(key, values)

        override fun putInt(key: String, value: Int) = put(key, value)

        override fun putLong(key: String, value: Long) = put(key, value)

        override fun putFloat(key: String, value: Float) = put(key, value)

        override fun putBoolean(key: String, value: Boolean) = put(key, value)

        override fun remove(key: String) = put(key, null)

        override fun clear() = apply { cleared = true }

        override fun commit(): Boolean {
            if (cleared) values.clear()
            for ((k, v) in changes) if (v == null) values.remove(k) else values[k] = v
            return true
        }

        override fun apply() {
            commit()
        }

        private fun put(key: String, value: Any?) = apply { changes[key] = value }
    }
}

/** The platform's AndroidKeyStore as far as Pairing uses it: one AES key it seals the group's secret with. */
class TestKeyStore : Provider(NAME, 1.0, "a key store for tests") {
    init {
        put("KeyStore.$NAME", Store::class.java.name)
    }

    class Store : KeyStoreSpi() {
        override fun engineGetKey(alias: String, password: CharArray?): Key? = key.takeIf { alias == "group" }

        override fun engineGetCertificateChain(alias: String): Array<Certificate>? = null

        override fun engineGetCertificate(alias: String): Certificate? = null

        override fun engineGetCreationDate(alias: String): Date? = null

        override fun engineSetKeyEntry(alias: String, key: Key, password: CharArray?, chain: Array<out Certificate>?) {}

        override fun engineSetKeyEntry(alias: String, key: ByteArray, chain: Array<out Certificate>?) {}

        override fun engineSetCertificateEntry(alias: String, cert: Certificate) {}

        override fun engineDeleteEntry(alias: String) {}

        override fun engineAliases(): Enumeration<String> = Collections.enumeration(listOf("group"))

        override fun engineContainsAlias(alias: String) = alias == "group"

        override fun engineSize() = 1

        override fun engineIsKeyEntry(alias: String) = alias == "group"

        override fun engineIsCertificateEntry(alias: String) = false

        override fun engineGetCertificateAlias(cert: Certificate): String? = null

        override fun engineStore(stream: OutputStream?, password: CharArray?) {}

        override fun engineLoad(stream: InputStream?, password: CharArray?) {}
    }

    companion object {
        const val NAME = "AndroidKeyStore"
        val key = SecretKeySpec(ByteArray(32) { 9 }, "AES")
    }
}
