import groovy.json.JsonSlurper

plugins {
    id("com.android.application") version "8.9.2"
    id("org.jetbrains.kotlin.android") version "2.1.20"
}

val desktop = rootDir.parentFile
val mygo = JsonSlurper().parse(desktop.resolve("mygo.json")) as Map<*, *>
val versionText = mygo["version"].toString()
val (major, minor, patch) = versionText.substringBefore('-').split('.').map { it.toInt() }
require(minor in 0..999 && patch in 0..999)

val campAssets by tasks.registering(Sync::class) {
    from(desktop.resolve("internal/app/camp")) { include("dawn.png", "dusk.png") }
    into(layout.buildDirectory.dir("generated/camp"))
}
val appIcon by tasks.registering(Sync::class) {
    from(desktop.resolve("resources")) { include("icon.png") }
    into(layout.buildDirectory.dir("generated/logo/drawable-nodpi"))
}
android {
    namespace = "dev.myade.app"
    compileSdk = 35
    defaultConfig {
        applicationId = mygo["identifier"].toString()
        minSdk = ((mygo["android"] as Map<*, *>)["minSdk"] as Number).toInt()
        targetSdk = 35
        versionName = versionText
        versionCode = major * 1_000_000 + minor * 1_000 + patch
    }
    sourceSets.getByName("main") {
        assets.srcDir(layout.buildDirectory.dir("generated/camp"))
        res.srcDir(layout.buildDirectory.dir("generated/logo"))
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}
kotlin {
    compilerOptions { jvmTarget.set(org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17) }
}
tasks.named("preBuild") { dependsOn(campAssets, appIcon) }

dependencies {
    implementation("com.google.zxing:core:3.5.3")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20250107")
}
