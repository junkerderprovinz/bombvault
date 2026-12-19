package bombvault.halleluja.design

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class ConditionsTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val state = DeviceState(charging = true, unmetered = false, battery = 64, idle = true, at = 1_780_000_000_000L)

    @Test
    fun everyFieldOfTheContractIsThere() {
        val json = JSONObject(conditionsJson(state))
        assertTrue(json.getBoolean("charging"))
        assertFalse(json.getBoolean("unmetered"))
        assertEquals(64, json.getInt("battery"))
        assertTrue(json.getBoolean("idle"))
        assertEquals(1_780_000_000_000L, json.getLong("at"))
        assertFalse(json.getBoolean("shizuku"))
    }

    @Test
    fun theEngineLearnsWhenShizukuIsReady() {
        assertTrue(JSONObject(conditionsJson(state.copy(shizuku = true))).getBoolean("shizuku"))
    }

    @Test
    fun theBatteryLevelIsAPercentageOfTheScale() {
        assertEquals(50, batteryPercent(level = 100, scale = 200))
        assertEquals(100, batteryPercent(level = 5, scale = 5))
    }

    @Test
    fun anUnknownBatteryScaleGivesZeroSoNoConditionPasses() {
        assertEquals(0, batteryPercent(level = -1, scale = -1))
        assertEquals(0, batteryPercent(level = 40, scale = 0))
    }

    @Test
    fun aPluggedPhoneIsCharging() {
        assertTrue(isCharging(plugged = 2))
        assertFalse(isCharging(plugged = 0))
    }

    @Test
    fun eachWriteReplacesTheFileBeforeIt() {
        writeConditions(folder.root, state)
        writeConditions(folder.root, state.copy(battery = 10))
        assertEquals(10, JSONObject(folder.root.resolve("conditions.json").readText()).getInt("battery"))
        assertFalse(folder.root.resolve("conditions.json.new").exists())
    }
}
