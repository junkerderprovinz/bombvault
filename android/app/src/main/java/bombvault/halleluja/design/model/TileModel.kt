package bombvault.halleluja.design.model

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/** [ByHand] is a phone where only the person can add the tile, in the quick settings themselves. */
enum class TileState { ByHand, Offer, Added }

/** Whether the tile sits in the quick settings, and the system's question that puts it there. */
class TileModel(
    private val canAsk: Boolean,
    private val added: () -> Boolean,
    /** Opens the system's question and reports whether the tile is there afterwards. */
    private val request: ((Boolean) -> Unit) -> Unit,
) {
    private val ui = MutableStateFlow(read())
    val state: StateFlow<TileState> = ui

    fun refresh() {
        ui.value = read()
    }

    fun add() {
        if (ui.value == TileState.Offer) request { there -> ui.value = if (there) TileState.Added else read() }
    }

    private fun read() = when {
        added() -> TileState.Added
        canAsk -> TileState.Offer
        else -> TileState.ByHand
    }
}
