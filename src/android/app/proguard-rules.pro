# Kotlin serialization generates its serializers; no blanket keep rule is needed.
-keepattributes RuntimeVisibleAnnotations,AnnotationDefault

-keep class go.** { *; }
-keep class org.itom.nativecore.** { *; }

# AGP 9.1.1 R8 crashes while optimizing the VPN service coroutine on RC1.
# Retain shrinking and renaming, limit the optimizer exception to this
# service and its compiler-generated state machines.
-keep,allowshrinking,allowobfuscation class org.itom.client.backend.ItomVpnService** { *; }
