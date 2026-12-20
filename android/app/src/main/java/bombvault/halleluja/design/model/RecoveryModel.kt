package bombvault.halleluja.design.model

import bombvault.halleluja.design.Phrase
import bombvault.halleluja.design.RecoveryKey
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/** [words] is empty for a key without words, such as one taken over from a desktop. Then [hex] is what to write down. */
data class RecoveryUi(val words: List<String> = emptyList(), val hex: String = "", val failed: Boolean = false)

/** The key to write down, as the engine backs up with it at the moment. */
class RecoveryModel(
    private val api: EngineApi,
    private val phrase: Phrase,
    /** The secrets whose words this phone knows. */
    private val secrets: () -> List<ByteArray>,
) {
    private val ui = MutableStateFlow(RecoveryUi())
    val state: StateFlow<RecoveryUi> = ui

    suspend fun refresh() {
        ui.value = try {
            val hex = api.backupKey()
            // The engine's key changes when the phone takes over other backups, so only words that give it are shown.
            val secret = secrets().firstOrNull { RecoveryKey(it).hex == hex }
            RecoveryUi(secret?.let(phrase::encode) ?: emptyList(), hex)
        } catch (_: EngineRefused) {
            RecoveryUi(failed = true)
        }
    }
}
