package bombvault.halleluja.design

import org.json.JSONObject
import java.io.DataInputStream
import java.io.OutputStream
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.security.MessageDigest
import java.util.Base64

/** A relay on a local port that speaks just enough WebSocket for one phone, step by step as a test drives it. */
class FakeRelay(private val readTimeoutMs: Int = 5_000) : AutoCloseable {
    private val server = ServerSocket(0, 1, InetAddress.getLoopbackAddress())
    private lateinit var socket: Socket
    private lateinit var input: DataInputStream
    private lateinit var output: OutputStream

    val url = "ws://127.0.0.1:${server.localPort}/relay/connect"

    /** Takes the phone's connection and lets it upgrade. */
    fun accept() {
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

    override fun close() {
        if (::socket.isInitialized) socket.close()
        server.close()
    }

    private companion object {
        const val WEBSOCKET_GUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
    }
}
