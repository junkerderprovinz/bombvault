package bombvault.halleluja.design

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class EngineRestartTest {
    @Test
    fun androidRestartsTheEngineOnlyWhereItMayComeBackInTheForeground() {
        assertTrue(restartsOnItsOwn(sdk = 30, batteryExempt = false))
        assertTrue(restartsOnItsOwn(sdk = 34, batteryExempt = true))
        assertFalse(restartsOnItsOwn(sdk = 31, batteryExempt = false))
        assertFalse(restartsOnItsOwn(sdk = 36, batteryExempt = false))
    }
}
