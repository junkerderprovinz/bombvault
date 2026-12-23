# Shizuku's process start is private and called by name, see Shizuku.kt.
-keepclassmembers class rikka.shizuku.Shizuku {
    private static rikka.shizuku.ShizukuRemoteProcess newProcess(java.lang.String[], java.lang.String[], java.lang.String);
}
-keep class rikka.shizuku.ShizukuRemoteProcess { *; }

# The engine starts this program by its name, see internal/androidapps/records.go.
-keep class bombvault.halleluja.design.Records {
    public static void main(java.lang.String[]);
}
