package bombvault.halleluja.design.ui

import bombvault.halleluja.design.ShizukuApps
import bombvault.halleluja.design.ShizukuEdition
import bombvault.halleluja.design.ShizukuState
import org.junit.Assert.assertEquals
import org.junit.Test

class ShizukuSheetTest {
    private val next = ShizukuApps(editions = setOf(ShizukuEdition.Next), current = ShizukuEdition.Next)
    private val two = ShizukuApps(editions = setOf(ShizukuEdition.Next, ShizukuEdition.Shevery))

    @Test
    fun whatIsNotInstalledCanBeFetchedInEveryState() {
        for (state in ShizukuState.entries) assertEquals(ShizukuStep.Get, editionStep(ShizukuEdition.Plus, next, state))
    }

    @Test
    fun theOnlyEditionGoesFromOpenOverConnectToConnected() {
        assertEquals(ShizukuStep.Open, editionStep(ShizukuEdition.Next, next, ShizukuState.Stopped))
        assertEquals(ShizukuStep.Connect, editionStep(ShizukuEdition.Next, next, ShizukuState.NeedsPermission))
        assertEquals(ShizukuStep.Connected, editionStep(ShizukuEdition.Next, next, ShizukuState.Ready))
    }

    @Test
    fun noEditionIsCalledConnectedWhileItIsUnknownWhichOneRuns() {
        assertEquals(ShizukuStep.Open, editionStep(ShizukuEdition.Next, two, ShizukuState.Ready))
        assertEquals(ShizukuStep.Open, editionStep(ShizukuEdition.Shevery, two, ShizukuState.Ready))
    }

    @Test
    fun besideTheConnectedEditionTheOtherOneCanBeOpened() {
        val apps = two.copy(current = ShizukuEdition.Shevery)
        assertEquals(ShizukuStep.Connected, editionStep(ShizukuEdition.Shevery, apps, ShizukuState.Ready))
        assertEquals(ShizukuStep.Open, editionStep(ShizukuEdition.Next, apps, ShizukuState.Ready))
    }

    @Test
    fun theRowLeadsToTheWindowWhereSomethingHasToBeChosen() {
        assertEquals(ShizukuStep.Get, shizukuRowStep(ShizukuApps(), ShizukuState.Missing))
        assertEquals(ShizukuStep.Connect, shizukuRowStep(next, ShizukuState.Stopped))
        assertEquals(ShizukuStep.Choose, shizukuRowStep(two, ShizukuState.Stopped))
        assertEquals(ShizukuStep.Connect, shizukuRowStep(two, ShizukuState.NeedsPermission))
        assertEquals(ShizukuStep.Connected, shizukuRowStep(two, ShizukuState.Ready))
    }
}
