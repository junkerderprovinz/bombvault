package bombvault.halleluja.design.model

import android.app.NotificationManager.IMPORTANCE_DEFAULT
import android.app.NotificationManager.IMPORTANCE_LOW
import android.app.NotificationManager.IMPORTANCE_NONE
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class NoticeSwitchesTest {
    /** Like Android, creating a channel that is there already can only make it quieter. */
    private class Channels(vararg there: Pair<String, Int>) : NoticeChannels {
        val importance = mutableMapOf(*there)
        val first = mutableMapOf<String, Int>()
        override var allowed = true
        override fun importance(channel: String) = importance[channel]
        override fun create(kind: NoticeKind, importance: Int) {
            first.putIfAbsent(kind.channel, importance)
            this.importance.merge(kind.channel, importance, ::minOf)
        }

        override fun delete(channel: String) {
            importance -= channel
        }
    }

    private val store = PhoneStore(MemoryValues())

    private fun switches(channels: Channels) = NoticeSwitches(store, channels).also { it.prepare() }

    private fun NoticeSwitches.on() = NoticeKind.entries.filter(::isOn)

    private fun NoticeSwitches.told(kind: NoticeKind): String {
        var did = ""
        tell(kind, show = { did += "shown" }, clear = { did += "cleared" })
        return did
    }

    @Test
    fun everyKindHasAChannelOfItsOwn() {
        val channels = Channels()
        switches(channels)
        assertEquals(mapOf("failed" to IMPORTANCE_DEFAULT, "overdue" to IMPORTANCE_DEFAULT, "damaged" to IMPORTANCE_DEFAULT, "comeback" to IMPORTANCE_DEFAULT, "changed" to IMPORTANCE_LOW), channels.importance)
    }

    @Test
    fun aSharedChannelThatWasOffLeavesEveryKindOff() {
        val channels = Channels("backups" to IMPORTANCE_NONE)
        val switches = switches(channels)
        assertFalse("backups" in channels.importance)
        assertEquals(emptyList<NoticeKind>(), switches.on())
        assertTrue(NoticeKind.entries.all { channels.importance[it.channel] == IMPORTANCE_NONE })
    }

    @Test
    fun aKindTakenOverAsOffIsBackAtFullVolumeOnceItIsSwitchedOn() {
        val channels = Channels("backups" to IMPORTANCE_NONE)
        switches(channels)
        assertEquals(NoticeKind.entries.associate { it.channel to it.importance }, channels.first)
    }

    @Test
    fun aSharedChannelThatWasSilentStaysSilentButOn() {
        val channels = Channels("backups" to IMPORTANCE_LOW)
        assertEquals(NoticeKind.entries, switches(channels).on())
        assertEquals(setOf(IMPORTANCE_LOW), channels.importance.values.toSet())
    }

    @Test
    fun aChannelSwitchedOffStaysOffOnTheNextStart() {
        val channels = Channels()
        switches(channels)
        channels.importance["overdue"] = IMPORTANCE_NONE
        assertEquals(listOf(NoticeKind.Failed, NoticeKind.Damaged, NoticeKind.Comeback, NoticeKind.Changed), switches(channels).on())
    }

    @Test
    fun aSwitchIsOnOnlyWhileTheAppAndAndroidAgree() {
        val channels = Channels()
        val switches = switches(channels)
        assertEquals(NoticeKind.entries, switches.on())
        switches.switch(NoticeKind.Failed, false)
        channels.importance["overdue"] = IMPORTANCE_NONE
        assertEquals(listOf(NoticeKind.Damaged, NoticeKind.Comeback, NoticeKind.Changed), switches.on())
        channels.allowed = false
        assertEquals(emptyList<NoticeKind>(), switches.on())
    }

    @Test
    fun switchingOnSaysWhatAndroidBlocks() {
        val channels = Channels()
        val switches = switches(channels)
        assertEquals(null, switches.switch(NoticeKind.Overdue, true))
        channels.importance["overdue"] = IMPORTANCE_NONE
        assertEquals(NoticeBlock.Channel, switches.switch(NoticeKind.Overdue, true))
        channels.allowed = false
        assertEquals(NoticeBlock.App, switches.switch(NoticeKind.Overdue, true))
        assertEquals(null, switches.switch(NoticeKind.Overdue, false))
    }

    @Test
    fun aKindBlockedInAndroidComesOnAsSoonAsAndroidLetsIt() {
        val channels = Channels()
        val switches = switches(channels)
        channels.importance["failed"] = IMPORTANCE_NONE
        switches.switch(NoticeKind.Failed, true)
        assertFalse(switches.isOn(NoticeKind.Failed))
        channels.importance["failed"] = IMPORTANCE_DEFAULT
        assertTrue(switches.isOn(NoticeKind.Failed))
    }

    @Test
    fun aNoticeOfAKindThatIsOffIsNotShown() {
        val switches = switches(Channels())
        switches.switch(NoticeKind.Failed, false)
        assertEquals("cleared", switches.told(NoticeKind.Failed))
        assertEquals("shown", switches.told(NoticeKind.Overdue))
    }

    @Test
    fun theSwitchesMoveAlongWithTheSettings() {
        store.notices = setOf(NoticeKind.Overdue)
        val moved = PhoneStore(MemoryValues()).also { it.restore(store.snapshot()) }
        assertEquals(setOf(NoticeKind.Overdue), moved.notices)
    }
}
