package bombvault.halleluja.design

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import java.security.KeyStore
import java.security.SecureRandom
import java.util.Base64
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * The engine's key, kept wrapped by an Android Keystore key that never leaves
 * the phone. The engine is a process of its own and cannot reach the Keystore,
 * so it gets the key in its environment at every start. A key that cannot be
 * unwrapped is not replaced: a new one would lock the engine out of its data.
 */
object EngineKey {
    private const val PREFS = "engine"
    private const val WRAPPED = "appKey"
    private const val ALIAS = "engine"
    private const val IV_SIZE = 12

    @Synchronized
    fun hex(context: Context): String {
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        prefs.getString(WRAPPED, null)?.let { return toHex(unwrap(it)) }
        val fresh = newKey()
        prefs.edit().putString(WRAPPED, wrap(fresh)).commit()
        return toHex(fresh)
    }

    private fun secretKey(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (store.getKey(ALIAS, null) as SecretKey?)?.let { return it }
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        generator.init(
            KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .build(),
        )
        return generator.generateKey()
    }

    private fun wrap(key: ByteArray): String {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, secretKey()) }
        return Base64.getEncoder().encodeToString(cipher.iv + cipher.doFinal(key))
    }

    private fun unwrap(stored: String): ByteArray {
        val raw = Base64.getDecoder().decode(stored)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, secretKey(), GCMParameterSpec(128, raw, 0, IV_SIZE))
        return cipher.doFinal(raw, IV_SIZE, raw.size - IV_SIZE)
    }
}

internal fun newKey(random: SecureRandom = SecureRandom()): ByteArray = ByteArray(32).also(random::nextBytes)

/** The form the engine reads: 64 lowercase hex characters. */
internal fun toHex(key: ByteArray): String = key.joinToString("") { "%02x".format(it) }
