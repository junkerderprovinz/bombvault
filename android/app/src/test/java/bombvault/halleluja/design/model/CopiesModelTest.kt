package bombvault.halleluja.design.model

import bombvault.halleluja.design.GroupInfo
import bombvault.halleluja.design.Server
import bombvault.halleluja.design.SettingsBackup
import bombvault.halleluja.design.SettingsFile
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException
import java.time.Instant
import java.time.ZoneId
import java.time.ZonedDateTime

class CopiesModelTest {
    private val berlin = ZoneId.of("Europe/Berlin")

    private fun at(text: String): Instant = ZonedDateTime.parse("${text}+01:00[Europe/Berlin]").toInstant()

    private class Shelf : CopyShelf {
        val files = linkedMapOf<String, String>()
        var refuse = false

        override fun names() = files.keys.toList()

        override fun write(name: String, text: String) {
            if (refuse) throw IOException("the folder is gone")
            files[name] = text
        }

        override fun delete(name: String) {
            files.remove(name)
        }
    }

    private class Keep(var password: String? = null) : PasswordKeep {
        override fun read() = password?.toCharArray()

        override fun write(password: CharArray?) {
            this.password = password?.let(::String)
        }
    }

    private val secrets = mapOf("secret" to "c2VjcmV0", "sign" to "c2lnbg==")

    private var servers = listOf(Server("a", "Tower", "https://tower.lan:3443/", "AB:CD"))

    private fun settings() = SettingsBackup(servers, emptyMap(), mapOf("oled" to true), GroupInfo("me", "Phone", "wss://relay.example/ws"), emptyMap())

    private var now = at("2026-12-21T10:00:00")

    private fun model(shelf: Shelf = Shelf(), keep: Keep = Keep(), values: Values = MemoryValues()) =
        CopiesModel(values, { shelf }, ::settings, { secrets }, keep, "1.0", { berlin }, { now })

    @Test
    fun aCopyIsNamedAfterTheMomentItWasMadeInUtc() {
        val name = CopyNames.of(Instant.parse("2026-12-21T02:00:00Z"))

        assertEquals("bombvault-auto-20261221-020000.json", name)
        assertEquals(Instant.parse("2026-12-21T02:00:00Z"), CopyNames.made(name))
    }

    @Test
    fun anExportSavedByHandIsNoCopy() {
        assertNull(CopyNames.made("bombvault-settings.json"))
        assertNull(CopyNames.made("bombvault-auto-2026.json"))
        assertNull(CopyNames.made("bombvault-auto-20261221-020000 (1).json"))
    }

    @Test
    fun theFirstCopyIsDueAtOnce() {
        assertNull(copyDue(null, null, now, CopyPlan(), berlin))
    }

    @Test
    fun aCopyIsDueTheSetDaysAfterTheNewestAtTheSetTime() {
        val due = copyDue(at("2026-12-20T10:00:00"), null, now, CopyPlan(everyDays = 2, minutes = 3 * 60 + 30), berlin)

        assertEquals(at("2026-12-22T03:30:00"), due)
    }

    @Test
    fun aLaterLookThatFoundNothingChangedCountsAsTheLast() {
        val due = copyDue(at("2026-12-10T03:00:00"), at("2026-12-20T03:00:00"), now, CopyPlan(), berlin)

        assertEquals(at("2026-12-21T03:00:00"), due)
    }

    @Test
    fun aCopyDatedAheadOfTheClockDoesNotHoldTheNextOneBack() {
        val due = copyDue(at("2027-03-01T03:00:00"), null, now, CopyPlan(), berlin)

        assertNull(due)
    }

    @Test
    fun theNextCopyShownSkipsATimeAlreadyPast() {
        assertEquals(at("2026-12-22T03:00:00"), nextCopy(null, CopyPlan(), now, berlin))
        assertEquals(at("2026-12-22T03:00:00"), nextCopy(at("2026-12-20T03:00:00"), CopyPlan(), now, berlin))
        assertEquals(at("2026-12-23T03:00:00"), nextCopy(at("2026-12-21T03:00:00"), CopyPlan(everyDays = 2), now, berlin))
    }

    @Test
    fun theOldestCopiesBeyondKeepGo() {
        val names = (1..5).map { CopyNames.of(Instant.parse("2026-12-0${it}T02:00:00Z")) }

        val gone = surplusCopies(names, 3, names.last())

        assertEquals(names.take(2).toSet(), gone.toSet())
    }

    @Test
    fun filesPutInTheFolderByHandAreNeverRemoved() {
        val names = listOf("bombvault-settings.json", "notes.txt") + (1..3).map { CopyNames.of(Instant.parse("2026-12-0${it}T02:00:00Z")) }

        val gone = surplusCopies(names, 1, names.last())

        assertFalse(gone.contains("bombvault-settings.json"))
        assertFalse(gone.contains("notes.txt"))
        assertEquals(2, gone.size)
    }

    @Test
    fun theCopyJustWrittenStaysEvenWhenOthersSortAfterIt() {
        val ahead = CopyNames.of(Instant.parse("2027-03-01T02:00:00Z"))
        val written = CopyNames.of(Instant.parse("2026-12-21T09:00:00Z"))

        assertEquals(listOf(ahead), surplusCopies(listOf(ahead, written), 1, written))
    }

    @Test
    fun aDueRunWritesACopyAndKeepsOnlyTheSetNumber() {
        val shelf = Shelf()
        val copies = model(shelf)
        copies.setPlan(CopyPlan(keep = 2))
        repeat(3) { day ->
            servers = servers + Server("s$day", "Server $day", "https://s$day.lan/", null)
            now = at("2026-12-2${day + 1}T03:00:00")
            assertTrue(copies.runIfDue())
        }

        assertEquals(2, shelf.files.size)
        assertEquals(listOf(at("2026-12-23T03:00:00"), at("2026-12-22T03:00:00")), copies.state.value.made)
    }

    @Test
    fun theCopiesOfAnotherInstallAreNeitherCountedNorRemoved() {
        val shelf = Shelf()
        val others = (18..21).map { CopyNames.of(at("2026-12-${it}T09:00:00")) }
        others.forEach { shelf.files[it] = "{}" }
        val copies = model(shelf)
        copies.setPlan(CopyPlan(keep = 1))
        assertTrue(copies.runIfDue())
        servers = servers + Server("b", "Office", "https://office.lan/", null)
        now = at("2026-12-22T03:00:00")
        assertTrue(copies.runIfDue())

        assertEquals(others + CopyNames.of(now), shelf.files.keys.toList())
        assertEquals(listOf(now), copies.state.value.made)
    }

    @Test
    fun theCopyWrittenLastBeforeAnUpdateStillCounts() {
        val shelf = Shelf()
        val values = MemoryValues()
        val name = CopyNames.of(at("2026-12-21T03:00:00"))
        shelf.files[name] = "{}"
        values.put("copies.print", "$name 00ff")

        assertEquals(listOf(at("2026-12-21T03:00:00")), model(shelf, values = values).state.value.made)
    }

    @Test
    fun aRunBeforeTheTimeWritesNothing() {
        val shelf = Shelf()
        val copies = model(shelf)
        copies.runIfDue()
        now = at("2026-12-22T02:59:00")
        servers = servers + Server("b", "Office", "https://office.lan/", null)

        assertFalse(copies.runIfDue())
        assertEquals(1, shelf.files.size)
    }

    @Test
    fun anUnchangedSetupMakesNoNewCopyAndWaitsForTheNextDay() {
        val shelf = Shelf()
        val copies = model(shelf)
        copies.runIfDue()
        now = at("2026-12-22T03:00:00")

        assertFalse(copies.runIfDue())
        assertEquals(1, shelf.files.size)
        assertEquals(at("2026-12-23T03:00:00"), copies.state.value.next)
    }

    @Test
    fun aCopyRemovedByHandIsMadeAgain() {
        val shelf = Shelf()
        val copies = model(shelf)
        copies.runIfDue()
        shelf.files.clear()
        now = at("2026-12-22T03:00:00")

        assertTrue(copies.runIfDue())
        assertEquals(1, shelf.files.size)
    }

    @Test
    fun nothingIsWrittenWhileTheSwitchIsOff() {
        val shelf = Shelf()
        val copies = model(shelf)
        copies.setPlan(CopyPlan(on = false))

        assertFalse(copies.runIfDue())
        assertTrue(shelf.files.isEmpty())
        assertNull(copies.state.value.next)
    }

    @Test
    fun withoutAPasswordTheCopyIsOpenAndCarriesNoSecret() {
        val shelf = Shelf()
        model(shelf).runIfDue()

        val text = shelf.files.values.single()
        val parsed = SettingsFile.parse(text)
        assertFalse(parsed.locked)
        assertFalse(parsed.withCredentials)
        for (value in secrets.values) assertFalse(text.contains(value))
        assertEquals(servers, parsed.backup.servers)
    }

    @Test
    fun withAPasswordAndCredentialsTheSecretsGoInLocked() {
        val shelf = Shelf()
        model(shelf, Keep("hunter2")).runIfDue()

        val parsed = SettingsFile.parse(shelf.files.values.single())
        assertTrue(parsed.locked)
        assertEquals(secrets, parsed.unlock("hunter2".toCharArray()))
    }

    @Test
    fun withAPasswordButCredentialsOffTheSecretsStayOut() {
        val shelf = Shelf()
        val copies = model(shelf, Keep("hunter2"))
        copies.setPlan(CopyPlan(credentials = false))
        copies.runIfDue()

        val parsed = SettingsFile.parse(shelf.files.values.single())
        assertTrue(parsed.locked)
        assertTrue(parsed.unlock("hunter2".toCharArray()).isEmpty())
    }

    @Test
    fun theStoredPasswordSurvivesACopy() {
        val keep = Keep("hunter2")
        model(Shelf(), keep).runIfDue()

        assertEquals("hunter2", keep.password)
    }

    @Test
    fun anExportUsesTheStoredPassword() {
        val parsed = SettingsFile.parse(model(keep = Keep("hunter2")).export())

        assertTrue(parsed.locked)
        assertEquals(secrets, parsed.unlock("hunter2".toCharArray()))
    }

    @Test
    fun anExportWithABackupPasswordSetSavesRightAwayAndAsksForNothing() {
        var asked = false
        var saved = 0

        startExport(locked = true, ask = { asked = true }, save = { saved++ })

        assertFalse(asked)
        assertEquals(1, saved)
    }

    @Test
    fun anExportWithoutABackupPasswordAsksForOneOfItsOwn() {
        var asked = false

        startExport(locked = false, ask = { asked = true }, save = { throw AssertionError("saved without asking") })

        assertTrue(asked)
    }

    @Test
    fun aPasswordOfTheExportsOwnLocksItAndTakesTheLoginsAlong() {
        val parsed = SettingsFile.parse(model().export("swordfish"))

        assertTrue(parsed.locked)
        assertEquals(secrets, parsed.unlock("swordfish".toCharArray()))
    }

    @Test
    fun anExportWithoutAnyPasswordIsOpen() {
        val parsed = SettingsFile.parse(model().export(""))

        assertFalse(parsed.locked)
        assertFalse(parsed.withCredentials)
    }

    @Test
    fun theStoredPasswordWinsOverOneTypedForTheExport() {
        val parsed = SettingsFile.parse(model(keep = Keep("hunter2")).export("swordfish"))

        assertEquals(secrets, parsed.unlock("hunter2".toCharArray()))
    }

    @Test
    fun aFailedWriteIsShownAndTriedAgainAfterAnHour() {
        val shelf = Shelf().apply { refuse = true }
        val copies = model(shelf)

        assertFalse(copies.runIfDue())
        assertEquals("the folder is gone", copies.state.value.failed)
        shelf.refuse = false
        now = now.plusSeconds(30 * 60)
        assertFalse(copies.runIfDue())
        now = now.plusSeconds(31 * 60)
        assertTrue(copies.runIfDue())
        assertNull(copies.state.value.failed)
    }

    @Test
    fun theSettingsOutliveTheModel() {
        val values = MemoryValues()
        model(values = values).setPlan(CopyPlan(on = false, everyDays = 3, minutes = 75, keep = 12, credentials = false))

        assertEquals(CopyPlan(on = false, everyDays = 3, minutes = 75, keep = 12, credentials = false), model(values = values).state.value.plan)
    }

    @Test
    fun theDefaultsFollowTheOtherApps() {
        assertEquals(CopyPlan(on = true, everyDays = 1, minutes = 180, keep = 7, credentials = true), model().state.value.plan)
    }
}
