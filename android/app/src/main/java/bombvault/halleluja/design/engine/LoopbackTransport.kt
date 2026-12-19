package bombvault.halleluja.design.engine

import bombvault.halleluja.design.Engine
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.net.HttpURLConnection
import java.net.URL

/** Talks to the engine on this phone, which listens on the loopback address only. */
class LoopbackTransport(private val port: () -> Int = { Engine.port }) : Transport {
    override suspend fun send(method: String, path: String, body: String?): Reply = withContext(Dispatchers.IO) {
        val p = port()
        if (p == 0) throw EngineRefused("the engine is not running")
        val c = URL("http://127.0.0.1:$p$path").openConnection() as HttpURLConnection
        try {
            c.requestMethod = method
            c.connectTimeout = 3000
            c.readTimeout = READ_MS
            c.setRequestProperty("Accept", "application/json")
            if (body != null) {
                c.doOutput = true
                c.setRequestProperty("Content-Type", "application/json")
                c.outputStream.use { it.write(body.toByteArray()) }
            }
            val code = c.responseCode
            val stream = if (code >= 400) c.errorStream else c.inputStream
            Reply(code, stream?.bufferedReader()?.use { it.readText() } ?: "")
        } catch (e: java.io.IOException) {
            throw EngineRefused(e.message ?: "the engine did not answer")
        } finally {
            c.disconnect()
        }
    }

    private companion object {
        // Starting a run answers at once; listing a big folder can take a while.
        const val READ_MS = 60_000
    }
}
