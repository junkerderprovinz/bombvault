package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.Question
import bombvault.halleluja.design.engine.SignInPhase
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

enum class SignInFault { Cancelled, Unreachable, NoBrowser }

sealed interface SignInStep {
    data object Idle : SignInStep

    /** The browser is open and the person signs in there. */
    data object Waiting : SignInStep
    data class Choose(val question: Question) : SignInStep

    /** [location] is what [StorageModel.saveFolder] takes. [account] is empty where the service does not name it. */
    data class Done(val location: String, val account: String) : SignInStep
    data class Failed(val fault: SignInFault) : SignInStep
}

/** Connects a storage whose sign-in is a page in the browser. */
class SignInModel(
    private val api: EngineApi,
    /** The two lines the page in the browser can end with. */
    private val done: String,
    private val failed: String,
    /** Opens an address in the browser and says whether there is one. */
    private val browse: (String) -> Boolean,
    private val timeZone: String,
    private val pollMs: Long = 1000,
) {
    private val step = MutableStateFlow<SignInStep>(SignInStep.Idle)
    val state: StateFlow<SignInStep> = step
    private var provider = ""

    /** Runs until the person has signed in to [provider], one of [SERVICES], and the storage answered. */
    suspend fun start(provider: String) {
        this.provider = provider
        step.value = SignInStep.Waiting
        try {
            val settings = if (provider == "zoho") mapOf("region" to zohoRegion()) else emptyMap()
            if (!browse(api.startSignIn(provider, settings, done, failed))) {
                api.cancelSignIn()
                step.value = SignInStep.Failed(SignInFault.NoBrowser)
                return
            }
            var phase = api.signInPhase()
            while (phase == SignInPhase.Waiting) {
                delay(pollMs)
                phase = api.signInPhase()
            }
            if (phase == SignInPhase.Done) connect(emptyMap()) else step.value = SignInStep.Failed(SignInFault.Cancelled)
        } catch (_: EngineRefused) {
            step.value = SignInStep.Failed(SignInFault.Unreachable)
        }
    }

    /** Answers the question of [SignInStep.Choose] with the value of one of its choices. */
    suspend fun answer(value: String) {
        val question = (step.value as? SignInStep.Choose)?.question ?: return
        step.value = SignInStep.Waiting
        try {
            connect(mapOf(question.name to value))
        } catch (_: EngineRefused) {
            step.value = SignInStep.Failed(SignInFault.Unreachable)
        }
    }

    suspend fun cancel() {
        step.value = SignInStep.Idle
        api.cancelSignIn()
    }

    private suspend fun connect(answers: Map<String, String>) {
        val got = api.connect(provider, answers)
        step.value = got.question?.let { SignInStep.Choose(it) } ?: SignInStep.Done(got.location, got.account)
    }

    // Zoho keeps accounts apart by region and turns one from another region away.
    private fun zohoRegion() = when {
        timeZone.startsWith("Europe/") -> "eu"
        timeZone.startsWith("Australia/") -> "com.au"
        timeZone == "Asia/Kolkata" || timeZone == "Asia/Calcutta" -> "in"
        timeZone == "Asia/Tokyo" -> "jp"
        timeZone == "Asia/Shanghai" -> "com.cn"
        else -> "com"
    }

    companion object {
        /** The storages that can be signed into in the browser, under the engine's names. */
        val SERVICES = setOf("gdrive", "onedrive", "dropbox", "pcloud", "box", "yandex", "zoho", "hidrive", "sharefile", "putio", "huaweidrive")
    }
}
