package bombvault.halleluja.design.ui

import io.github.junkerderprovinz.glimstone.ArtGroup
import io.github.junkerderprovinz.glimstone.ArtMotion
import io.github.junkerderprovinz.glimstone.ArtPaint
import io.github.junkerderprovinz.glimstone.ArtShape
import io.github.junkerderprovinz.glimstone.GlimArtData

/** Pictures in the house style for what the house set only draws as a computer. */
object PhonePictures {
    val alone: GlimArtData by lazy {
        GlimArtData("phone-alone", floatArrayOf(0f, 0f, 120f, 100f), scene = true, listOf(
            ArtGroup(listOf(
                ArtGroup(listOf(
                    ArtShape("M46 6H74A9 9 0 0 1 83 15V85A9 9 0 0 1 74 94H46A9 9 0 0 1 37 85V15A9 9 0 0 1 46 6Z", fill = ArtPaint.StoneShade, layer = 1),
                    ArtShape("M37 6L83 6L41 94L37 94Z", fill = ArtPaint.Stone, layer = 1),
                ), layer = 1, clip = "M46 6H74A9 9 0 0 1 83 15V85A9 9 0 0 1 74 94H46A9 9 0 0 1 37 85V15A9 9 0 0 1 46 6Z"),
                ArtShape("M46 13H74A4 4 0 0 1 78 17V77A4 4 0 0 1 74 81H46A4 4 0 0 1 42 77V17A4 4 0 0 1 46 13Z", fill = ArtPaint.Deep, layer = 1),
                ArtShape("M54.5 86H65.5A1.5 1.5 0 0 1 67 87.5V87.5A1.5 1.5 0 0 1 65.5 89H54.5A1.5 1.5 0 0 1 53 87.5V87.5A1.5 1.5 0 0 1 54.5 86Z", fill = ArtPaint.Deep, layer = 1),
            ), part = 2, layer = 1),
            ArtGroup(listOf(
                ArtGroup(listOf(
                    ArtShape("M48 37H56A2 2 0 0 1 58 39V41A2 2 0 0 1 56 43H48A2 2 0 0 1 46 41V39A2 2 0 0 1 48 37Z", fill = ArtPaint.AccentShade, layer = 3),
                    ArtGroup(listOf(
                        ArtShape("M49 40H71A3 3 0 0 1 74 43V57A3 3 0 0 1 71 60H49A3 3 0 0 1 46 57V43A3 3 0 0 1 49 40Z", fill = ArtPaint.AccentShade, layer = 3),
                        ArtShape("M46 40L74 40L52 60L46 60Z", fill = ArtPaint.Accent, layer = 3),
                    ), layer = 3, clip = "M49 40H71A3 3 0 0 1 74 43V57A3 3 0 0 1 71 60H49A3 3 0 0 1 46 57V43A3 3 0 0 1 49 40Z"),
                ), layer = 3, motion = ArtMotion.POP or ArtMotion.IDLE),
            ), part = 3, layer = 3),
        ))
    }

    val server: GlimArtData by lazy {
        GlimArtData("phone-server", floatArrayOf(0f, 0f, 120f, 100f), scene = true, listOf(
            ArtGroup(listOf(
                ArtGroup(listOf(
                    ArtShape("M13 18H35A7 7 0 0 1 42 25V75A7 7 0 0 1 35 82H13A7 7 0 0 1 6 75V25A7 7 0 0 1 13 18Z", fill = ArtPaint.StoneShade, layer = 1),
                    ArtShape("M6 18L42 18L11 82L6 82Z", fill = ArtPaint.Stone, layer = 1),
                ), layer = 1, clip = "M13 18H35A7 7 0 0 1 42 25V75A7 7 0 0 1 35 82H13A7 7 0 0 1 6 75V25A7 7 0 0 1 13 18Z"),
                ArtShape("M13 24H35A3 3 0 0 1 38 27V69A3 3 0 0 1 35 72H13A3 3 0 0 1 10 69V27A3 3 0 0 1 13 24Z", fill = ArtPaint.Deep, layer = 1),
                ArtShape("M20.25 75.5H27.75A1.25 1.25 0 0 1 29 76.75V76.75A1.25 1.25 0 0 1 27.75 78H20.25A1.25 1.25 0 0 1 19 76.75V76.75A1.25 1.25 0 0 1 20.25 75.5Z", fill = ArtPaint.Deep, layer = 1),
            ), part = 2, layer = 1),
            ArtGroup(listOf(
                ArtGroup(listOf(
                    ArtShape("M86 14H110A8 8 0 0 1 118 22V78A8 8 0 0 1 110 86H86A8 8 0 0 1 78 78V22A8 8 0 0 1 86 14Z", fill = ArtPaint.StoneShade, layer = 2),
                    ArtShape("M78 14L118 14L74 86L78 86Z", fill = ArtPaint.Stone, layer = 2),
                ), layer = 2, clip = "M86 14H110A8 8 0 0 1 118 22V78A8 8 0 0 1 110 86H86A8 8 0 0 1 78 78V22A8 8 0 0 1 86 14Z"),
                ArtShape("M87 22H109A3 3 0 0 1 112 25V31A3 3 0 0 1 109 34H87A3 3 0 0 1 84 31V25A3 3 0 0 1 87 22Z", fill = ArtPaint.Deep, layer = 2),
                ArtShape("M103.5 28A2.5 2.5 0 1 0 108.5 28A2.5 2.5 0 1 0 103.5 28Z", fill = ArtPaint.Accent, layer = 2),
                ArtShape("M87 40H109A3 3 0 0 1 112 43V49A3 3 0 0 1 109 52H87A3 3 0 0 1 84 49V43A3 3 0 0 1 87 40Z", fill = ArtPaint.Deep, layer = 2),
                ArtShape("M103.5 46A2.5 2.5 0 1 0 108.5 46A2.5 2.5 0 1 0 103.5 46Z", fill = ArtPaint.Accent, layer = 2),
                ArtShape("M87 58H109A3 3 0 0 1 112 61V67A3 3 0 0 1 109 70H87A3 3 0 0 1 84 67V61A3 3 0 0 1 87 58Z", fill = ArtPaint.Deep, layer = 2),
                ArtShape("M103.5 64A2.5 2.5 0 1 0 108.5 64A2.5 2.5 0 1 0 103.5 64Z", fill = ArtPaint.Accent, layer = 2),
            ), part = 3, layer = 2),
            ArtGroup(listOf(
                ArtShape("M42 50H78", stroke = ArtPaint.StoneShade, width = 4f, roundCap = true, layer = 2),
            ), part = 4, layer = 2),
            ArtGroup(listOf(
                ArtGroup(listOf(
                    ArtShape("M55 50A5 5 0 1 0 65 50A5 5 0 1 0 55 50Z", fill = ArtPaint.Accent, layer = 3),
                    ArtShape("M63.54 46.46A5 5 0 0 1 56.46 53.54Z", fill = ArtPaint.AccentShade, layer = 3),
                ), layer = 3, motion = ArtMotion.POP or ArtMotion.IDLE or ArtMotion.IDLE_X),
            ), part = 5, layer = 3),
        ))
    }

    /** A backup on its way into an open bin. */
    val thrownAway: GlimArtData by lazy {
        GlimArtData("phone-thrown-away", floatArrayOf(0f, 0f, 120f, 100f), scene = true, listOf(
            ArtGroup(listOf(
                ArtGroup(listOf(
                    ArtGroup(listOf(
                        ArtShape("M74 0H106A8 8 0 0 1 114 8V12A8 8 0 0 1 106 20H74A8 8 0 0 1 66 12V8A8 8 0 0 1 74 0Z", fill = ArtPaint.Detail, layer = 1),
                        ArtGroup(listOf(
                            ArtShape("M12 12H168A12 12 0 0 1 180 24V28A12 12 0 0 1 168 40H12A12 12 0 0 1 0 28V24A12 12 0 0 1 12 12Z", fill = ArtPaint.StoneShade, layer = 1),
                            ArtShape("M0 12L180 12L0 40Z", fill = ArtPaint.Stone, layer = 1),
                        ), layer = 1, clip = "M12 12H168A12 12 0 0 1 180 24V28A12 12 0 0 1 168 40H12A12 12 0 0 1 0 28V24A12 12 0 0 1 12 12Z"),
                    ), layer = 1, matrix = floatArrayOf(0.0673f, 0.2511f, -0.2511f, 0.0673f, 73f, 1.36f)),
                ), layer = 1, motion = ArtMotion.POP),
            ), part = 2, layer = 1),
            ArtGroup(listOf(
                ArtGroup(listOf(
                    ArtGroup(listOf(
                        ArtShape("M44.32 33H59.68A4.32 4.32 0 0 1 64 37.32V52.68A4.32 4.32 0 0 1 59.68 57H44.32A4.32 4.32 0 0 1 40 52.68V37.32A4.32 4.32 0 0 1 44.32 33Z", fill = ArtPaint.AccentShade, layer = 2),
                        ArtShape("M40 33L64 33L40 57Z", fill = ArtPaint.Accent, layer = 2),
                    ), layer = 2, clip = "M44.32 33H59.68A4.32 4.32 0 0 1 64 37.32V52.68A4.32 4.32 0 0 1 59.68 57H44.32A4.32 4.32 0 0 1 40 52.68V37.32A4.32 4.32 0 0 1 44.32 33Z"),
                    ArtShape("M40 40.2H64V42.36H40Z", fill = ArtPaint.AccentShade, layer = 2),
                    ArtShape("M48.16 46.44H55.84A1.44 1.44 0 0 1 57.28 47.88V47.88A1.44 1.44 0 0 1 55.84 49.32H48.16A1.44 1.44 0 0 1 46.72 47.88V47.88A1.44 1.44 0 0 1 48.16 46.44Z", fill = ArtPaint.Cut, layer = 2),
                ), layer = 2, motion = ArtMotion.POP or ArtMotion.IDLE),
            ), part = 3, layer = 2),
            ArtGroup(listOf(
                ArtGroup(listOf(
                    ArtGroup(listOf(
                        ArtShape("M14 46H166L152 202Q150 216 136 216H44Q30 216 28 202Z", fill = ArtPaint.StoneShade, layer = 3),
                        ArtShape("M14 46H166L14 216Z", fill = ArtPaint.Stone, layer = 3),
                    ), layer = 3, clip = "M14 46H166L152 202Q150 216 136 216H44Q30 216 28 202Z"),
                    ArtShape("M64 72H64A4 4 0 0 1 68 76V184A4 4 0 0 1 64 188H64A4 4 0 0 1 60 184V76A4 4 0 0 1 64 72Z", fill = ArtPaint.Detail, layer = 3),
                    ArtShape("M90 72H90A4 4 0 0 1 94 76V184A4 4 0 0 1 90 188H90A4 4 0 0 1 86 184V76A4 4 0 0 1 90 72Z", fill = ArtPaint.Detail, layer = 3),
                    ArtShape("M116 72H116A4 4 0 0 1 120 76V184A4 4 0 0 1 116 188H116A4 4 0 0 1 112 184V76A4 4 0 0 1 116 72Z", fill = ArtPaint.Detail, layer = 3),
                ), layer = 3, matrix = floatArrayOf(0.26f, 0f, 0f, 0.26f, 32.6f, 40.8f)),
            ), part = 4, layer = 3),
        ))
    }
}
