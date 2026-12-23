package bombvault.halleluja.design.ui

import bombvault.halleluja.design.ui.AppController.Companion.BACKUP
import bombvault.halleluja.design.ui.AppController.Companion.OVERVIEW
import bombvault.halleluja.design.ui.AppController.Companion.PAIR
import bombvault.halleluja.design.ui.AppController.Companion.RECEIVER
import bombvault.halleluja.design.ui.AppController.Companion.SCHEDULE
import bombvault.halleluja.design.ui.AppController.Companion.SERVERS
import bombvault.halleluja.design.ui.AppController.Companion.SETTINGS
import bombvault.halleluja.design.ui.AppController.Companion.STORAGE
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class PageBeforeTest {
    @Test
    fun aSettingOpenedFromATabLeadsBackToThatTab() = assertEquals(BACKUP, pageBefore(SCHEDULE, SCHEDULE, BACKUP))

    @Test
    fun aSettingOpenedFromTheListLeadsBackToTheList() = assertEquals(SETTINGS, pageBefore(SCHEDULE, SETTINGS, BACKUP))

    @Test
    fun theListLeadsBackToTheTabOfTheGear() = assertEquals(BACKUP, pageBefore(SETTINGS, SETTINGS, BACKUP))

    @Test
    fun aPageBelowTheOpenedOneLeadsUpFirst() = assertEquals(SERVERS, pageBefore(PAIR, SERVERS, OVERVIEW))

    @Test
    fun theListForgetsThePageOpenedFromATab() {
        val way = SettingsWay()
        way.opened(STORAGE, OVERVIEW)
        listOf(STORAGE, RECEIVER, PAIR, SERVERS).forEach(way::shown)
        assertEquals(SETTINGS, way.before(SERVERS))
        way.shown(SETTINGS)
        way.shown(STORAGE)
        assertEquals(SETTINGS, way.before(STORAGE))
        assertEquals(OVERVIEW, way.before(SETTINGS))
    }

    @Test
    fun everyTabLeadsToTheOverviewWhichLeavesTheApp() {
        assertEquals(OVERVIEW, pageBefore(BACKUP, "", OVERVIEW))
        assertNull(pageBefore(OVERVIEW, "", OVERVIEW))
    }
}
