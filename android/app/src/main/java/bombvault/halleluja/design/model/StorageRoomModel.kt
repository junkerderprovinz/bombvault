package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.PlaceRoom
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/** How full the chosen place is. Every value is null while the place cannot say. */
class StorageRoomModel(private val api: EngineApi, private val store: PhoneStore) {
    private val ui = MutableStateFlow(PlaceRoom())
    val state: StateFlow<PlaceRoom> = ui

    suspend fun refresh() {
        ui.value = try {
            store.storage?.let { api.room(it.repo) } ?: PlaceRoom()
        } catch (e: EngineRefused) {
            PlaceRoom(signedOut = e.code == EngineApi.SIGNED_OUT, cardMissing = e.code == EngineApi.CARD_MISSING)
        }
    }
}
