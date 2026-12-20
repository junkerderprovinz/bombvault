package bombvault.halleluja.design.model

import bombvault.halleluja.design.Phrase
import bombvault.halleluja.design.PhraseError
import bombvault.halleluja.design.SettingsBackup
import bombvault.halleluja.design.SettingsFile
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.withContext

enum class SettingsArea { Servers, Look, Phone }

/** Where the import of a settings file stands. */
sealed interface ImportStep {
    data object None : ImportStep
    data class Password(val wrong: Boolean) : ImportStep
    data class Words(val error: PhraseError?) : ImportStep

    /** What the file [name] holds. [exportedAt] is 0 and [app] empty in a file that does not say. */
    data class Preview(val name: String, val exportedAt: Long, val app: String, val servers: Int, val withCredentials: Boolean, val areas: List<SettingsArea>) : ImportStep
    data object Done : ImportStep
    data class Refused(val why: SettingsFile.Why) : ImportStep
}

/** Reads a settings file and puts it in only once the person has seen what it holds. */
class ImportModel(
    /** The pairing's secret that twelve words stand for, in base64. */
    private val secretOf: (String) -> Result<String>,
    private val apply: (SettingsBackup, secrets: Map<String, String>) -> Unit,
) {
    private val step = MutableStateFlow<ImportStep>(ImportStep.None)
    val state: StateFlow<ImportStep> = step

    private var file: SettingsFile.Parsed? = null
    private var name = ""
    private var secrets = emptyMap<String, String>()

    /** Takes the content of the file called [name], or null for one that could not be read. */
    fun open(text: String?, name: String = "") {
        cancel()
        this.name = name
        try {
            val parsed = SettingsFile.parse(text ?: throw SettingsFile.Refused(SettingsFile.Why.Broken))
            file = parsed
            if (parsed.locked) step.value = ImportStep.Password(wrong = false) else opened(parsed)
        } catch (e: SettingsFile.Refused) {
            step.value = ImportStep.Refused(e.why)
        }
    }

    suspend fun unlock(password: String) {
        val parsed = file ?: return
        try {
            secrets = withContext(Dispatchers.Default) { parsed.unlock(password.toCharArray()) }
            opened(parsed)
        } catch (_: SettingsFile.WrongPassword) {
            step.value = ImportStep.Password(wrong = true)
        } catch (e: SettingsFile.Refused) {
            cancel()
            step.value = ImportStep.Refused(e.why)
        }
    }

    fun words(text: String) {
        val parsed = file ?: return
        secretOf(text).fold(
            {
                secrets = mapOf("secret" to it)
                step.value = preview(parsed)
            },
            { step.value = ImportStep.Words((it as Phrase.Refused).reason) },
        )
    }

    fun confirm() {
        if (step.value !is ImportStep.Preview) return
        apply(file!!.backup, secrets)
        cancel()
        step.value = ImportStep.Done
    }

    fun cancel() {
        file = null
        secrets = emptyMap()
        step.value = ImportStep.None
    }

    private fun opened(parsed: SettingsFile.Parsed) {
        step.value = if (parsed.needsWords) ImportStep.Words(null) else preview(parsed)
    }

    private fun preview(parsed: SettingsFile.Parsed): ImportStep.Preview {
        val (look, phone) = parsed.backup.launcher.keys.partition { it == "theme" || it.startsWith("look.") }
        val areas = listOfNotNull(
            SettingsArea.Servers.takeIf { parsed.backup.servers.isNotEmpty() || parsed.backup.group != null },
            SettingsArea.Look.takeIf { look.isNotEmpty() || "oled" in parsed.backup.phone },
            SettingsArea.Phone.takeIf { phone.isNotEmpty() || parsed.backup.phone.keys.any { it != "oled" } },
        )
        return ImportStep.Preview(name, parsed.origin.exportedAt, parsed.origin.app, parsed.backup.servers.size, parsed.withCredentials, areas)
    }
}
