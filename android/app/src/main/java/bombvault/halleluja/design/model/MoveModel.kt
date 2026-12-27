package bombvault.halleluja.design.model

import bombvault.halleluja.design.Phrase
import bombvault.halleluja.design.PhraseError
import bombvault.halleluja.design.RecoveryKey
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.MoveJob
import bombvault.halleluja.design.engine.OldApp
import bombvault.halleluja.design.engine.OldPhone
import bombvault.halleluja.design.engine.OldSet
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update

enum class MoveStep { Where, Key, Search, Found, Run, Done }

enum class MoveProblem { NotAKey, WrongKey, NothingFound, Unreachable, OwnBackups, Busy, Other }

data class MoveUi(
    val step: MoveStep = MoveStep.Where,
    val problem: MoveProblem? = null,
    /** The engine's own words behind [problem]. */
    val detail: String = "",
    /** What is wrong with the typed words, with [MoveProblem.NotAKey]. */
    val refused: PhraseError? = null,
    val place: Storage? = null,
    val phone: OldPhone? = null,
    val root: Boolean = false,
    /** Whether this phone can take the records of the old one. */
    val recordsCome: Boolean = false,
    val apps: Set<String> = emptySet(),
    val sets: Set<String> = emptySet(),
    /** Whether the plans and settings of the old phone come along. */
    val settings: Boolean = false,
    val wifi: Boolean = false,
    val records: Set<PhoneRecord> = emptySet(),
    val job: MoveJob = MoveJob(),
    /** The apps of the old phone that do not run on this one. */
    val unfit: List<OldApp> = emptyList(),
) {
    /** The apps this phone can bring back. Without root that takes a backup of the app itself. */
    val movable: List<OldApp> get() = phone?.apps.orEmpty().filter { it !in unfit && (root || "apk" in it.parts) }

    /** The folders that can be put back where they were. */
    val movableSets: List<OldSet> get() = phone?.sets.orEmpty().filter { it.path.isNotEmpty() }

    val movableRecords: Set<PhoneRecord> get() = if (recordsCome) PhoneRecord.of(phone?.records.orEmpty()) else emptySet()
}

/**
 * Brings the last backup of an old phone to this one. Until [start] the old
 * place is only read. From then on this phone backs up there as well.
 */
class MoveModel(
    private val api: EngineApi,
    private val store: PhoneStore,
    private val device: String,
    private val phrase: Phrase,
    private val here: ThisPhone,
    /** Keeps the secret behind the typed words, so this phone can show them later. */
    private val keepSecret: (ByteArray) -> Unit,
    private val pollMs: Long = 1000,
) {
    private val ui = MutableStateFlow(store.moveEnded?.let { MoveUi(step = MoveStep.Done, job = MoveJob(errors = it)) } ?: MoveUi())
    val state: StateFlow<MoveUi> = ui

    // The place becomes this phone's own when the person confirms, so until then it is kept out of the store.
    private val places = StorageModel(api, PhoneStore(MemoryValues()), backsUp = false)
    private var key: RecoveryKey? = null

    /** The place that was added for this move and goes again when it is left. */
    private var added: Storage? = null

    suspend fun chooseFolder(volume: Volume, path: List<String>, label: String) = choose { places.chooseFolder(volume, path, label) }

    suspend fun chooseRemote(kind: String, name: String, location: String, folder: String) =
        choose { places.saveFolder(kind, name, location, folder) }

    private suspend fun choose(add: suspend () -> Storage) {
        dropAdded()
        ui.value = try {
            MoveUi(step = MoveStep.Key, place = add().also { added = it })
        } catch (e: EngineRefused) {
            MoveUi(problem = MoveProblem.Other, detail = e.message ?: "")
        }
    }

    /** Looks in a place the engine knows already, such as the one this phone was set up with. */
    suspend fun usePlace(place: Storage) {
        dropAdded()
        ui.value = MoveUi(step = MoveStep.Key, place = place)
    }

    /** Opens the place with the key as typed and shows what it holds. */
    suspend fun look(typed: String) {
        val place = ui.value.place ?: return
        val read = RecoveryKey.read(typed, phrase).getOrElse { e ->
            ui.update { it.copy(step = MoveStep.Key, problem = MoveProblem.NotAKey, detail = "", refused = (e as Phrase.Refused).reason) }
            return
        }
        open(place, read)
    }

    /** Reads the place once more, as after root was allowed, which brings in more of it. */
    suspend fun lookAgain() {
        open(ui.value.place ?: return, key ?: return)
    }

    private suspend fun open(place: Storage, read: RecoveryKey) {
        ui.update { it.copy(step = MoveStep.Search, problem = null, detail = "", refused = null) }
        try {
            val status = api.status()
            val root = status.root
            val phone = api.lookAtOldPhone(place.repo, read.hex)
            key = read
            val found = MoveUi(
                step = MoveStep.Found, place = place, phone = phone, root = root, recordsCome = status.records,
                unfit = phone.apps.filterNot { here.runs(it.minSdk, it.abis) },
            )
            ui.value = found.copy(
                apps = found.movable.map { it.packageName }.toSet(),
                sets = found.movableSets.map { it.name }.toSet(),
                settings = phone.settings != null,
                wifi = root && phone.wifi,
                records = found.movableRecords,
            )
        } catch (e: EngineRefused) {
            refused(e, if (e.code == "move-wrong-key") MoveStep.Key else MoveStep.Where)
        }
    }

    /** One step back, or false on the first, where Back leaves the move. */
    suspend fun back(): Boolean {
        when (ui.value.step) {
            MoveStep.Where -> return false
            MoveStep.Key -> cancel()
            else -> ui.update { MoveUi(step = MoveStep.Key, place = it.place) }
        }
        return true
    }

    fun toggleApp(pkg: String) = ui.update { it.copy(apps = if (pkg in it.apps) it.apps - pkg else it.apps + pkg) }

    fun allApps(on: Boolean) = ui.update { it.copy(apps = if (on) it.movable.map { app -> app.packageName }.toSet() else emptySet()) }

    fun allSets(on: Boolean) = ui.update { it.copy(sets = if (on) it.movableSets.map { set -> set.name }.toSet() else emptySet()) }

    fun toggleSet(name: String) = ui.update { it.copy(sets = if (name in it.sets) it.sets - name else it.sets + name) }

    fun setSettings(on: Boolean) = ui.update { it.copy(settings = on && it.phone?.settings != null) }

    fun setWifi(on: Boolean) = ui.update { it.copy(wifi = on && it.root && it.phone?.wifi == true) }

    fun toggleRecord(record: PhoneRecord) = ui.update { it.copy(records = if (record in it.records) it.records - record else it.records + record) }

    /** Leaves out the records Android [refused]. */
    fun withoutRecords(refused: Set<PhoneRecord>) = ui.update { it.copy(records = it.records - refused) }

    /**
     * Restores what is chosen, makes the place this phone's own and returns once the restore ended. [giveBack] ends the time as the SMS
     * app, which can end the process too.
     */
    suspend fun start(giveBack: (suspend () -> Unit)? = null) {
        val now = ui.value
        val place = now.place ?: return
        val opened = key ?: return
        if (now.step != MoveStep.Found) return
        ui.update { it.copy(step = MoveStep.Run, problem = null, job = MoveJob(running = true)) }
        try {
            api.startMove(place.repo, opened.hex, now.apps.toList(), now.sets.associateWith { emptyList() }, now.wifi, now.records.map { it.engine })
        } catch (e: EngineRefused) {
            return refused(e, MoveStep.Found)
        }
        opened.secret?.let(keepSecret)
        added = null
        key = null
        goOnFromHere(place, if (now.settings) now.phone?.settings else null)
        watch(giveBack)
    }

    /** Follows a move that was under way when the app was opened again. */
    suspend fun resume() {
        val job = try {
            api.move()
        } catch (_: EngineRefused) {
            return
        }
        if (!job.running) return
        ui.update { it.copy(step = MoveStep.Run, job = job) }
        watch()
    }

    /** Says that the person has seen how the move ended. */
    fun seen() {
        store.moveEnded = null
    }

    /** Leaves the move. The old place and its backups stay as they are. */
    suspend fun cancel() {
        dropAdded()
        key = null
        ui.value = MoveUi()
    }

    private suspend fun goOnFromHere(place: Storage, settings: Map<String, String>?) {
        settings?.let(store::restore)
        store.storage = place
        store.phoneMode = true
        // Whoever typed the key has it.
        store.keyWritten = true
        try {
            ScheduleModel(api, store).save()
            api.keepChoices(device, store.snapshot())
        } catch (e: EngineRefused) {
            ui.update { it.copy(problem = MoveProblem.Other, detail = e.message ?: "") }
        }
    }

    private suspend fun watch(giveBack: (suspend () -> Unit)? = null) {
        var missed = 0
        while (missed < MISSED_MAX) {
            try {
                val job = api.move()
                missed = 0
                ui.update { it.copy(job = job) }
                if (!job.running) {
                    if (giveBack != null) {
                        store.moveEnded = job.errors
                        giveBack()
                    }
                    return ui.update { it.copy(step = MoveStep.Done) }
                }
            } catch (e: EngineRefused) {
                // The engine can be slow to answer while it restores a large folder.
                missed++
                ui.update { it.copy(detail = e.message ?: "") }
            }
            delay(pollMs)
        }
        ui.update { it.copy(step = MoveStep.Done, problem = MoveProblem.Other, job = it.job.copy(running = false)) }
    }

    private suspend fun dropAdded() {
        val place = added ?: return
        added = null
        try {
            api.deleteRepo(place.repo)
        } catch (_: EngineRefused) {
            // An unused place left in the engine's list does no harm.
        }
    }

    private fun refused(e: EngineRefused, step: MoveStep) {
        val problem = when (e.code) {
            "move-wrong-key" -> MoveProblem.WrongKey
            "move-nothing-found" -> MoveProblem.NothingFound
            "move-unreachable" -> MoveProblem.Unreachable
            "adopt-own-backups" -> MoveProblem.OwnBackups
            "adopt-busy" -> MoveProblem.Busy
            else -> MoveProblem.Other
        }
        ui.update { it.copy(step = step, problem = problem, detail = e.message ?: "") }
    }

    private companion object {
        /** How many questions in a row may stay unanswered before the move counts as lost. */
        const val MISSED_MAX = 30
    }
}
