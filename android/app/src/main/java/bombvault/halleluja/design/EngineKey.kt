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

    /** The secrets behind the twelve words, one wrapped secret per line. */
    private const val RECOVERY = "recovery"
    private const val ALIAS = "engine"
    private const val IV_SIZE = 12

    @Synchronized
    fun hex(context: Context): String {
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        prefs.getString(WRAPPED, null)?.let { return toHex(unwrap(it)) }
        val fresh = RecoveryKey(newSecret())
        prefs.edit().putString(WRAPPED, wrap(fromHex(fresh.hex))).putString(RECOVERY, wrap(fresh.secret!!)).commit()
        return fresh.hex
    }

    /** The secrets whose words this phone can show: its own, and those of phones it took over. */
    @Synchronized
    fun secrets(context: Context): List<ByteArray> =
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString(RECOVERY, "")!!.lines().filter { it.isNotEmpty() }.map(::unwrap)

    /** Keeps the [secret] of a phone this one took over, so its words can be shown again. */
    @Synchronized
    fun keep(context: Context, secret: ByteArray) {
        if (secrets(context).any(secret::contentEquals)) return
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        prefs.edit().putString(RECOVERY, listOf(prefs.getString(RECOVERY, "")!!, wrap(secret)).filter { it.isNotEmpty() }.joinToString("\n")).commit()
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

    /** Seals [key] with the Keystore key, for anything else the app keeps on the phone too. */
    @Synchronized
    fun wrap(key: ByteArray): String {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, secretKey()) }
        return Base64.getEncoder().encodeToString(cipher.iv + cipher.doFinal(key))
    }

    @Synchronized
    fun unwrap(stored: String): ByteArray {
        val raw = Base64.getDecoder().decode(stored)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, secretKey(), GCMParameterSpec(128, raw, 0, IV_SIZE))
        return cipher.doFinal(raw, IV_SIZE, raw.size - IV_SIZE)
    }
}

internal fun newSecret(random: SecureRandom = SecureRandom()): ByteArray = ByteArray(Phrase.SECRET_LEN).also(random::nextBytes)

/** The form the engine reads: 64 lowercase hex characters. */
internal fun toHex(key: ByteArray): String = key.joinToString("") { "%02x".format(it) }

internal fun fromHex(key: String): ByteArray = key.chunked(2).map { it.toInt(16).toByte() }.toByteArray()
