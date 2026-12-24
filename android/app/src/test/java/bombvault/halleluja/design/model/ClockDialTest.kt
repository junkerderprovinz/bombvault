package bombvault.halleluja.design.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.math.cos
import kotlin.math.sin

class ClockDialTest {
    private fun at(face: ClockFace, degrees: Double, reach: Double): Int {
        val angle = Math.toRadians(degrees)
        return face.valueAt((reach * sin(angle)).toFloat(), (-reach * cos(angle)).toFloat())
    }

    @Test
    fun theOuterRingHoldsOneToTwelve() {
        assertEquals(12, at(ClockFace.Hours, 0.0, 0.8))
        assertEquals(3, at(ClockFace.Hours, 90.0, 0.8))
        assertEquals(11, at(ClockFace.Hours, 330.0, 0.8))
    }

    @Test
    fun theInnerRingHoldsTheAfternoonAndMidnight() {
        assertEquals(0, at(ClockFace.Hours, 0.0, 0.52))
        assertEquals(15, at(ClockFace.Hours, 90.0, 0.52))
        assertEquals(23, at(ClockFace.Hours, 330.0, 0.52))
    }

    @Test
    fun everyMinuteCanBeReached() {
        assertEquals((0..59).toList(), (0..59).map { at(ClockFace.Minutes, it * 6.0, 0.8) })
    }

    @Test
    fun aPointJustBeforeTheTopIsMinuteZero() = assertEquals(0, at(ClockFace.Minutes, 358.0, 0.8))

    @Test
    fun everyValueIsFoundWhereItStands() {
        for (face in ClockFace.entries) for (value in 0..face.last) {
            val reach = if (face.isInner(value)) ClockFace.INNER else ClockFace.OUTER
            assertEquals(value, at(face, face.angleOf(value).toDouble(), reach.toDouble()))
        }
    }

    @Test
    fun onlyTheHoursHaveAnInnerRing() {
        assertTrue(ClockFace.Hours.isInner(0))
        assertFalse(ClockFace.Hours.isInner(12))
        assertFalse(ClockFace.Minutes.isInner(30))
    }

    @Test
    fun theHandTakesTheShortWayRound() {
        assertEquals(366f, nearestTurn(354f, 6f), 0f)
        assertEquals(-6f, nearestTurn(6f, 354f), 0f)
        assertEquals(90f, nearestTurn(0f, 90f), 0f)
    }

    @Test
    fun theWheelTurnsToTheNearestRowOfAValue() {
        assertEquals(119, nearestRow(121, 59, 60))
        assertEquals(121, nearestRow(119, 1, 60))
        assertEquals(24, nearestRow(24, 0, 24))
        assertEquals(20, nearestRow(23, 20, 24))
    }

    @Test
    fun aFaceChangesItsHalfOfTheTimeAlone() {
        assertEquals(15 * 60 + 37, ClockFace.Hours.put(3 * 60 + 37, 15))
        assertEquals(3 * 60 + 41, ClockFace.Minutes.put(3 * 60 + 37, 41))
        assertEquals(3, ClockFace.Hours.of(3 * 60 + 37))
        assertEquals(37, ClockFace.Minutes.of(3 * 60 + 37))
    }
}
