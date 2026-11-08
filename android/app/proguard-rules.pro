# kotlinx.serialization: keep generated serializers of the model classes.
-keepattributes *Annotation*, InnerClasses
-dontnote kotlinx.serialization.**
-keep,includedescriptorclasses class io.github.mortendnk.touchhub.**$$serializer { *; }
-keepclassmembers class io.github.mortendnk.touchhub.** {
    *** Companion;
}
-keepclasseswithmembers class io.github.mortendnk.touchhub.** {
    kotlinx.serialization.KSerializer serializer(...);
}

# Retrofit interfaces are used through reflection.
-keep,allowobfuscation,allowshrinking interface io.github.mortendnk.touchhub.network.TouchHubApi
-keepattributes Signature, Exceptions
-keep,allowobfuscation,allowshrinking class kotlin.coroutines.Continuation
-keep,allowobfuscation,allowshrinking class retrofit2.Response

# OkHttp / zxing optional dependencies.
-dontwarn okhttp3.internal.platform.**
-dontwarn org.conscrypt.**
-dontwarn org.bouncycastle.**
-dontwarn org.openjsse.**
