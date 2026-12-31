package bombvault.halleluja.design.model

import bombvault.halleluja.design.RootState
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.PlaceRoom
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class OpenPointsModelTest {
    private val battery = MutableStateFlow(BatteryState.Exempt)
    private val room = MutableStateFlow(PlaceRoom())

    private fun report(ok: Boolean) = ServerView(listOf(ServerJob("nextcloud", 100, ok, running = false)), emptyList())

    @Test
    fun aPointGoesOnceItIsSettled() = runBlocking {
        val store = phoneStore()
        val m = OpenPointsModel(store, battery, room)
        battery.value = BatteryState.Optimised
        room.value = PlaceRoom(used = 95, free = 5)
        m.server("s1", "Tower", report(ok = false))

        val open = m.points.first()
        assertEquals(listOf(OpenPoint.KeyNotWritten, OpenPoint.BatteryOptimised, OpenPoint.StorageFull(95)), open.take(3))
        assertEquals("Tower", (open[3] as OpenPoint.ServerJobFailed).server)

        m.keyWritten()
        battery.value = BatteryState.Exempt
        room.value = PlaceRoom(used = 50, free = 50)
        m.server("s1", "Tower", report(ok = true))

        assertEquals(emptyList<OpenPoint>(), m.points.first())
        assertTrue(store.keyWritten)
    }

    @Test
    fun aPhoneThatDoesNotBackItselfUpHasNoPointsOfItsOwn() = runBlocking {
        val store = phoneStore().also { it.phoneMode = false }
        battery.value = BatteryState.Optimised
        room.value = PlaceRoom(used = 95, free = 5)
        val m = OpenPointsModel(store, battery, room)

        assertEquals(emptyList<OpenPoint>(), m.current())

        store.phoneMode = true
        m.refresh()
        assertEquals(3, m.current().size)
    }

    @Test
    fun whatAServerAddedLeavesTheBackupAgainWhenItMayNotChangeItAnyMore() {
        val store = phoneStore().also {
            it.records = setOf(PhoneRecord.Contacts, PhoneRecord.Messages)
            it.askedRecords = setOf(PhoneRecord.Messages)
            it.askedFolders = setOf("Music")
        }
        store.dropAsked()
        assertEquals(setOf(PhoneRecord.Contacts), store.records)
        assertEquals(emptySet<PhoneRecord>() to emptySet<String>(), store.askedRecords to store.askedFolders)
    }

    @Test
    fun whatAServerAddedIsOpenUntilThePersonHasAnswered() {
        val store = phoneStore().also {
            it.keyWritten = true
            it.askedRecords = setOf(PhoneRecord.Messages)
            it.askedFolders = setOf("Music")
        }
        val m = OpenPointsModel(store, battery, room)
        assertEquals(listOf(OpenPoint.NotAllowed(setOf(PhoneRecord.Messages), files = true)), m.current())

        store.answered(setOf(PhoneRecord.Messages), emptySet())
        store.askedFolders = emptySet()
        m.refresh()
        assertEquals(emptyList<OpenPoint>(), m.current())
    }

    @Test
    fun aPlaceCountsAsFullFromNinetyPercentAndNeverWhenItCannotSay() {
        assertFalse(PlaceRoom(used = 89, free = 11).full)
        assertTrue(PlaceRoom(used = 90, free = 10).full)
        assertFalse(PlaceRoom(used = null, free = 1).full)
        assertNull(PlaceRoom(used = 5).percent)
    }

    @Test
    fun aPlaceThatDoesNotAnswerIsUnknown() = runBlocking {
        val engine = FakeEngine("GET /api/android/storage" to """{"ok":true,"used":900,"free":100,"total":1000}""")
        val m = StorageRoomModel(EngineApi(engine), phoneStore())
        m.refresh()
        assertEquals(PlaceRoom(900, 100), m.state.value)

        engine.answer("GET /api/android/storage", """{"ok":true,"used":null,"free":null,"total":null}""")
        m.refresh()
        assertEquals(PlaceRoom(), m.state.value)

        engine.answer("GET /api/android/storage", """{"ok":false,"error":"gone"}""")
        m.refresh()
        assertEquals(PlaceRoom(), m.state.value)
    }

    @Test
    fun anEndedSignInIsAPointUntilThePlaceAnswersAgain() = runBlocking {
        val engine = FakeEngine("GET /api/android/storage" to """{"ok":false,"error":"trust token expired","code":"signed-out"}""")
        val store = phoneStore().also { it.keyWritten = true }
        val place = StorageRoomModel(EngineApi(engine), store)
        val m = OpenPointsModel(store, battery, place.state)

        place.refresh()
        assertEquals(listOf(OpenPoint.SignedOut(store.storage!!)), m.current())

        engine.answer("GET /api/android/storage", """{"ok":false,"error":"no such host"}""")
        place.refresh()
        assertEquals(emptyList<OpenPoint>(), m.current())
    }

    @Test
    fun aMissingCardIsAPointUntilItIsBackInThePhone() = runBlocking {
        val engine = FakeEngine("GET /api/android/storage" to """{"ok":false,"error":"the card or stick that holds this place is not in the phone","code":"card-missing"}""")
        val store = phoneStore().also { it.keyWritten = true }
        val place = StorageRoomModel(EngineApi(engine), store)
        val m = OpenPointsModel(store, battery, place.state)

        place.refresh()
        assertEquals(listOf(OpenPoint.CardMissing), m.current())

        engine.answer("GET /api/android/storage", """{"ok":true,"used":10,"free":990,"total":1000}""")
        place.refresh()
        assertEquals(emptyList<OpenPoint>(), m.current())
    }

    @Test
    fun theBatteryRequestIsSkippedOnceTheAppIsExempt() {
        var exempt = false
        var opened = 0
        val m = BatteryModel({ exempt }, { opened++; true })
        assertEquals(BatteryState.Unknown, m.state.value)

        assertTrue(m.ask())
        assertEquals(BatteryState.Optimised, m.state.value)

        exempt = true
        m.refresh()
        assertEquals(BatteryState.Exempt, m.state.value)
        assertTrue(m.ask())
        assertEquals(1, opened)
    }

    private class Su(var answer: RootState) {
        var known: RootState? = null
        var on = false
        var asked = 0
        var restarts = 0

        val model by lazy {
            RootModel({ known }, { on }, { wanted ->
                if (wanted) {
                    asked++
                    known = answer
                }
                on = wanted && known == RootState.Granted
            }, { restarts++ }, Dispatchers.Unconfined)
        }
    }

    @Test
    fun rootIsAskedForOnlyWhenItIsSwitchedOn() = runBlocking {
        val su = Su(RootState.Granted)
        su.model.refresh()
        assertEquals(RootUi(RootStep.NotAsked, on = false), su.model.state.value)
        assertEquals(0, su.asked)

        su.model.turnOn()
        assertEquals(RootUi(RootStep.Allowed, on = true), su.model.state.value)
        assertEquals(1, su.restarts)

        su.model.turnOff()
        assertEquals(RootUi(RootStep.Allowed, on = false), su.model.state.value)
        assertEquals(2, su.restarts)
    }

    @Test
    fun rootCanBeAskedForAgainAfterAManagerHidItsSu() = runBlocking {
        val su = Su(RootState.Absent)
        su.model.turnOn()
        assertTrue(su.model.state.value.askable)

        su.answer = RootState.Granted
        su.model.turnOn()
        assertEquals(RootUi(RootStep.Allowed, on = true), su.model.state.value)
        assertFalse(RootUi(RootStep.Waiting).askable)
    }

    @Test
    fun aRefusalAndAPhoneWithoutRootAreToldApartAndRestartNothing() = runBlocking {
        for ((answer, step) in listOf(RootState.Denied to RootStep.Refused, RootState.Absent to RootStep.NotFound)) {
            val su = Su(answer)
            su.model.turnOn()
            assertEquals(RootUi(step, on = false), su.model.state.value)
            assertEquals(0, su.restarts)
        }
    }

    @Test
    fun theSetupShowsThatItWaitsWhileThePromptIsOpen() = runBlocking {
        var seen: RootStep? = null
        lateinit var m: RootModel
        m = RootModel({ null }, { false }, { seen = m.state.value.step }, {}, Dispatchers.Unconfined)
        m.turnOn()
        assertEquals(RootStep.Waiting, seen)
    }
}
