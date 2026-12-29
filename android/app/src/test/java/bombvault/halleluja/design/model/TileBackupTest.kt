package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.Failure
import bombvault.halleluja.design.engine.Run
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.async
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class TileBackupTest {
    private val now = 10_000L

    private fun face(
        ready: Boolean = true,
        starting: Boolean = false,
        failed: Boolean = false,
        run: Run = Run(),
        files: Boolean = false,
        last: Long = 0,
    ) = tileFace(ready, starting, failed, run, files, last, now)

    @Test
    fun theTileSaysWhatIsGoingOn() {
        assertEquals(TileFace.NotSetUp, face(ready = false, files = true))
        assertEquals(TileFace.Running(25), face(run = Run(running = true, kind = "backup", total = 4, done = 1)))
        assertEquals(TileFace.Running(null), face(starting = true, last = 9_990))
        assertEquals(TileFace.Running(null), face(files = true))
        assertEquals(TileFace.Failed, face(failed = true, last = 9_990))
        assertEquals(TileFace.Failed, face(run = Run(kind = "backup", failures = listOf(Failure("x"))), last = 9_990))
        assertEquals(TileFace.JustNow, face(run = Run(kind = "restore", failures = listOf(Failure("x"))), last = 9_990))
        assertEquals(TileFace.Last(5_000), face(last = 5_000))
        assertEquals(TileFace.Never, face())
    }

    private fun status(running: Boolean) = """{"ok":true,"root":false,"run":{"running":$running,"kind":"backup","total":2,"done":1}}"""

    private fun engine(running: Boolean = false) = FakeEngine(
        "GET /api/android/status" to status(running),
        "GET /api/android/apps" to """{"ok":true,"apps":[{"package":"a.one","label":"One","lastBackup":4000}]}""",
        "GET /api/files" to """{"ok":true,"fileSets":[{"id":"s","name":"BombVault_Fotos","lastBackup":5000}]}""",
        "POST /api/files/sets" to """{"ok":true,"id":"set"}""",
    )

    private fun tile(engine: FakeEngine, up: Boolean = true, store: PhoneStore = phoneStore(), bringUp: suspend () -> Boolean = { true }): TileBackup {
        val api = EngineApi(engine)
        return TileBackup(api, store, BackupNow(api, store, "My phone"), { up }, bringUp) { now }
    }

    @Test
    fun theLastBackupIsTheLatestOfAppsAndFolders() = runBlocking {
        assertEquals(TileFace.Last(5_000), tile(engine()).face())
    }

    @Test
    fun aBackupOfAnAppThatIsGoneStillCounts() = runBlocking {
        val engine = engine()
        engine.answer("GET /api/android/runs", """{"ok":true,"runs":[{"id":"p1","kind":"backup","status":"success","startedAt":5900,"finishedAt":6000}]}""")
        assertEquals(TileFace.Last(6_000), tile(engine).face())
    }

    @Test
    fun aBackupOfTheRecordsAloneCounts() = runBlocking {
        val engine = FakeEngine("GET /api/android/versions" to """{"ok":true,"versions":[{"id":1,"package":"sms","part":"sms","at":4500}]}""")
        assertEquals(TileFace.Last(4_500), tile(engine).face())
    }

    @Test
    fun whileTheEngineIsOffThePhoneSaysWhenItLastStartedOne() = runBlocking {
        val engine = engine()
        assertEquals(TileFace.Last(3_000), tile(engine, up = false, store = phoneStore().also { it.lastRun = 3_000 }).face())
        assertTrue(engine.sent.isEmpty())
    }

    @Test
    fun aTapStartsOneBackupHoweverOftenItComes() = runBlocking {
        val engine = engine()
        val up = CompletableDeferred<Boolean>()
        val t = tile(engine, up = false) { up.await() }
        val first = async(start = CoroutineStart.UNDISPATCHED) { t.tap() }
        t.tap()
        assertEquals(TileFace.Running(null), t.face())
        up.complete(true)
        first.await()
        assertEquals(1, engine.bodies("POST /api/android/apps/backup").size)
    }

    @Test
    fun aTapDuringABackupStartsNoSecondOne() = runBlocking {
        val engine = engine(running = true)
        val t = tile(engine)
        t.tap()
        assertTrue(engine.bodies("POST /api/android/apps/backup").isEmpty())
        assertEquals(TileFace.Running(50), t.face())
    }

    @Test
    fun aFailedTapShowsUntilALaterBackupWorks() = runBlocking {
        val engine = engine()
        assertEquals(TileFace.Failed, tile(engine) { false }.also { it.tap() }.face())

        engine.answer("POST /api/android/apps/backup", """{"ok":false,"error":"no"}""")
        val t = tile(engine)
        t.tap()
        assertEquals(TileFace.Failed, t.face())

        engine.answer("GET /api/files", """{"ok":true,"fileSets":[{"id":"s","name":"x","lastBackup":$now}]}""")
        assertEquals(TileFace.JustNow, t.face())
    }

    @Test
    fun theTileIsOfferedOnlyWhereTheSystemCanAskForIt() {
        var there = false
        var answer: (Boolean) -> Unit = {}
        val m = TileModel(canAsk = true, { there }) { answer = it }
        assertEquals(TileState.Offer, m.state.value)
        m.add()
        answer(false)
        assertEquals(TileState.Offer, m.state.value)
        m.add()
        answer(true)
        assertEquals(TileState.Added, m.state.value)

        assertEquals(TileState.ByHand, TileModel(canAsk = false, { there }) {}.state.value)
        there = true
        assertEquals(TileState.Added, TileModel(canAsk = false, { there }) {}.state.value)
    }
}
