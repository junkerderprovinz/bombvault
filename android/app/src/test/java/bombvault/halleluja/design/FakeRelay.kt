package bombvault.halleluja.design

import org.json.JSONObject
import java.io.DataInputStream
import java.io.EOFException
import java.io.OutputStream
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.net.SocketTimeoutException
import java.security.MessageDigest
import java.util.Base64

/** A relay on a local port that speaks just enough WebSocket for one phone, step by step as a test drives it. */
class FakeRelay(private val readTimeoutMs: Int = 5_000) : AutoCloseable {
    private val server = ServerSocket(0, 1, InetAddress.getLoopbackAddress())
    private lateinit var socket: Socket
    private lateinit var input: DataInputStream
    private lateinit var output: OutputStream

    val url = "ws://127.0.0.1:${server.localPort}/relay/connect"

    /** Takes the phone's connection and lets it upgrade, or throws SocketTimeoutException when none comes. */
    fun accept() {
        server.soTimeout = readTimeoutMs
        socket = server.accept().apply { soTimeout = readTimeoutMs }
        input = DataInputStream(socket.getInputStream())
        output = socket.getOutputStream()
        var key = ""
        while (true) {
            val line = generateSequence { input.read().takeIf { it != '\n'.code } }.joinToString("") { it.toChar().toString() }.trimEnd('\r')
            if (line.isEmpty()) break
            if (line.startsWith("Sec-WebSocket-Key:", ignoreCase = true)) key = line.substringAfter(':').trim()
        }
        val accept = Base64.getEncoder().encodeToString(MessageDigest.getInstance("SHA-1").digest((key + WEBSOCKET_GUID).toByteArray()))
        output.write("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: $accept\r\n\r\n".toByteArray())
        output.flush()
    }

    fun send(type: String, data: JSONObject) {
        val payload = JSONObject().put("type", type).put("data", data).toString().toByteArray()
        output.write(0x81)
        if (payload.size < 126) {
            output.write(payload.size)
        } else {
            output.write(126)
            output.write(payload.size shr 8)
            output.write(payload.size and 0xff)
        }
        output.write(payload)
        output.flush()
    }

    /** The type of the next message the phone sent, or "close" when it closed the connection instead. */
    fun next(): String = frame()?.getString("type") ?: "close"

    /** The next message the phone sent, or null when it closed the connection instead. */
    fun frame(): JSONObject? {
        val op = input.readUnsignedByte() and 0x0f
        var size = (input.readUnsignedByte() and 0x7f).toLong()
        if (size == 126L) size = input.readUnsignedShort().toLong() else if (size == 127L) size = input.readLong()
        val mask = ByteArray(4).also(input::readFully)
        val data = ByteArray(size.toInt()).also(input::readFully)
        for (i in data.indices) data[i] = (data[i].toInt() xor mask[i % 4].toInt()).toByte()
        return if (op == 8) null else JSONObject(String(data))
    }

    /** Lets the phone in: the challenge, and the type of what it sent back. */
    fun greet(): String {
        send("challenge", JSONObject().put("nonce", Base64.getEncoder().encodeToString(ByteArray(32))))
        return next()
    }

    /** Says that [instance] is on the relay, sealed under [keys] like the kit's announce. */
    fun announce(keys: GroupKeys, instance: GroupInstance) {
        val who = JSONObject().put("name", instance.member).put("deployment", "unraid").put("client", false)
        val sealed = Relay.seal(keys.frameKey, "announce\u0000${instance.id}", who.toString().toByteArray())
        send("announce", JSONObject().put("instanceId", instance.id).put("sealed", Base64.getEncoder().encodeToString(sealed)))
    }

    /**
     * Answers the phone's calls to [instance] until it goes quiet or [forMs]
     * passed, each with the body [answer] gives for its path, signed with the
     * instance's key. A call [answer] has nothing for stays unanswered, and
     * one to a path [lose] names gets the relay's word that nobody answered.
     */
    fun serve(keys: GroupKeys, instance: GroupInstance, forMs: Long = Long.MAX_VALUE, lose: (String) -> Boolean = { false }, answer: (String) -> String?) {
        val until = System.currentTimeMillis() + forMs.coerceAtMost(Long.MAX_VALUE / 2)
        while (System.currentTimeMillis() < until) {
            val f = try {
                frame() ?: return
            } catch (_: SocketTimeoutException) {
                return
            } catch (_: EOFException) {
                return
            }
            if (f.getString("type") != "proxy-request") continue
            val d = f.getJSONObject("data")
            val rid = d.getString("requestId")
            val target = d.getString("target")
            if (target != instance.id) continue
            val sealed = Base64.getDecoder().decode(d.getString("sealed"))
            val call = JSONObject(String(Relay.open(keys.frameKey, "proxy-request\u0000$rid\u0000$target", sealed)!!))
            if (lose(call.getString("path"))) {
                send("proxy-response", JSONObject().put("requestId", rid).put("error", "timeout"))
                continue
            }
            val body = answer(call.getString("path"))?.toByteArray() ?: continue
            val sig = Proof.sign(instance.seed, MemberKey.message(MemberKey.RESULT, 200, rid.toByteArray(), target.toByteArray(), MemberKey.sha256(sealed), body))
            val b64 = Base64.getEncoder()
            val reply = JSONObject().put("status", 200).put("body", b64.encodeToString(body)).put("key", b64.encodeToString(instance.key)).put("sig", b64.encodeToString(sig))
            val out = Relay.seal(keys.frameKey, "proxy-response\u0000$rid", reply.toString().toByteArray())
            send("proxy-response", JSONObject().put("requestId", rid).put("sealed", b64.encodeToString(out)))
        }
    }

    override fun close() {
        if (::socket.isInitialized) socket.close()
        server.close()
    }

    private companion object {
        const val WEBSOCKET_GUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
    }
}

/** An instance of the group: the id BombVault knows it by, and the key its relay id comes from. */
class GroupInstance(val member: String, seedByte: Int) {
    val seed = ByteArray(32) { seedByte.toByte() }
    val key: ByteArray = Proof.publicKey(seed)
    val id = MemberKey.instanceId(key)
}
