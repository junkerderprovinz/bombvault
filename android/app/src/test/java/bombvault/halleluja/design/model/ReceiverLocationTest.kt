package bombvault.halleluja.design.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ReceiverLocationTest {
    @Test
    fun theLoginBecomesTheRepositoryAddressOfThatUser() {
        val body = """{"ok":true,"host":"192.168.1.20","port":8001,"user":"pixel","password":"s3cret"}"""
        assertEquals("rest:http://pixel:s3cret@192.168.1.20:8001/pixel", receiverLocation(body))
    }

    @Test
    fun aSpecialCharacterInTheLoginIsEscaped() {
        val body = """{"ok":true,"host":"nas","port":8000,"user":"a b","password":"p@ss/word"}"""
        assertEquals("rest:http://a%20b:p%40ss%2Fword@nas:8000/a%20b", receiverLocation(body))
    }

    @Test
    fun anAnswerWithoutALoginGivesNoAddress() {
        assertNull(receiverLocation("""{"ok":false,"error":"x"}"""))
        assertNull(receiverLocation("""{"ok":true,"host":"nas","port":8000,"user":"","password":""}"""))
        assertNull(receiverLocation("<html>proxy error</html>"))
    }
}
