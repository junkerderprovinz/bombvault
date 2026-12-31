package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.PlaceRoom
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.update

/** Something the overview asks the person to settle. */
sealed interface OpenPoint {
    /** The [place] of the backups refuses the sign-in it was connected with. */
    data class SignedOut(val place: Storage) : OpenPoint

    /** The memory card or stick the place lies on is out of the phone. */
    data object CardMissing : OpenPoint
    data object KeyNotWritten : OpenPoint
    data object BatteryOptimised : OpenPoint
    data class StorageFull(val percent: Int) : OpenPoint

    /** A server put [records] or, with [files], folders into the backup that Android has not let the app read. */
    data class NotAllowed(val records: Set<PhoneRecord>, val files: Boolean) : OpenPoint
    data class ServerJobFailed(val serverId: String, val server: String, val job: ServerJob) : OpenPoint
}

/** The open points in the order the overview shows them. A point is gone as soon as what it watches is settled. */
class OpenPointsModel(
    private val store: PhoneStore,
    private val battery: StateFlow<BatteryState>,
    private val room: StateFlow<PlaceRoom>,
) {
    private class Own(val place: Storage?, val keyWritten: Boolean, val asked: OpenPoint.NotAllowed?)

    private val own = MutableStateFlow(readOwn())
    private val failed = MutableStateFlow<Map<String, OpenPoint.ServerJobFailed>>(emptyMap())

    val points: Flow<List<OpenPoint>> = combine(own, battery, room, failed, ::pointsOf)

    /** The points as they stand, for the first frame. */
    fun current(): List<OpenPoint> = pointsOf(own.value, battery.value, room.value, failed.value)

    /** Reads the choices kept on the phone again, after one of them changed. */
    fun refresh() {
        own.value = readOwn()
    }

    fun keyWritten() {
        store.keyWritten = true
        refresh()
    }

    /** Takes in what a server reported. One that does not answer keeps its last report. */
    fun server(id: String, name: String, view: ServerView) {
        val job = view.warning
        failed.update { if (job == null) it - id else it + (id to OpenPoint.ServerJobFailed(id, name, job)) }
    }

    /** Drops the points of a server that was removed from the app. */
    fun forgetServer(id: String) = failed.update { it - id }

    private fun readOwn() = Own(
        place = store.storage.takeIf { store.phoneMode },
        keyWritten = store.keyWritten,
        asked = OpenPoint.NotAllowed(store.askedRecords, store.askedFolders.isNotEmpty()).takeIf { it.files || it.records.isNotEmpty() },
    )

    private fun pointsOf(own: Own, battery: BatteryState, room: PlaceRoom, failed: Map<String, OpenPoint.ServerJobFailed>): List<OpenPoint> =
        buildList {
            if (own.place != null) {
                if (room.signedOut) add(OpenPoint.SignedOut(own.place))
                if (room.cardMissing) add(OpenPoint.CardMissing)
                if (!own.keyWritten) add(OpenPoint.KeyNotWritten)
                own.asked?.let(::add)
                if (battery == BatteryState.Optimised) add(OpenPoint.BatteryOptimised)
                room.percent?.takeIf { room.full }?.let { add(OpenPoint.StorageFull(it)) }
            }
            addAll(failed.values.sortedByDescending { it.job.at })
        }
}
