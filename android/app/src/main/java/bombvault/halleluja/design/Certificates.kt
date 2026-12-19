package bombvault.halleluja.design

import android.content.Context
import android.util.Base64
import android.util.Log
import java.io.File
import java.security.KeyStore

/**
 * The certificate authorities somebody installed in Android's settings, such as
 * the one a self-hosted storage server is signed with. Android keeps them where
 * only the system can read them, so they are written out as PEM for the engine.
 */
object Certificates {
    private const val TAG = "BombVault"
    private const val USER = "user:"

    private fun file(context: Context) = File(Engine.home(context), "user-cas.pem")

    /** The bundle, or null while nothing is installed or the store cannot be read. */
    fun userBundle(context: Context): File? {
        val pem = try {
            val store = KeyStore.getInstance("AndroidCAStore").apply { load(null) }
            val text = StringBuilder()
            for (alias in store.aliases().toList().filter { it.startsWith(USER) }.sorted()) {
                val cert = store.getCertificate(alias) ?: continue
                text.append("-----BEGIN CERTIFICATE-----\n")
                text.append(Base64.encodeToString(cert.encoded, Base64.DEFAULT))
                text.append("-----END CERTIFICATE-----\n")
            }
            text.toString()
        } catch (e: Exception) {
            Log.w(TAG, "could not read the installed certificate authorities: ${e.javaClass.simpleName}")
            return null
        }
        val target = file(context)
        if (pem.isEmpty()) {
            target.delete()
            return null
        }
        target.writeText(pem)
        return target
    }
}
