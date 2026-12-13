import java.security.KeyStore
import java.security.MessageDigest
import java.security.PrivateKey
import java.security.cert.X509Certificate
import java.net.URI
import java.nio.file.Files
import java.nio.file.StandardCopyOption
import java.nio.file.attribute.PosixFilePermission
import java.io.File
import java.util.Properties
import org.gradle.api.tasks.testing.Test
import org.gradle.api.artifacts.component.ComponentIdentifier
import org.gradle.api.artifacts.component.ModuleComponentIdentifier
import org.gradle.api.artifacts.component.ProjectComponentIdentifier
import org.gradle.api.artifacts.result.ResolvedDependencyResult
import groovy.json.JsonOutput

plugins {
    id("com.android.application")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
}

val protobufLiteRuntimeCoordinate = "com.google.protobuf:protobuf-javalite:4.35.1"
val protobufLiteRuntimeSha256 = "45d3769189888e491ab7d58125f2014c2a86fb8104c7aa3878c723943fce7a14"
val workRuntimeCoordinate = "androidx.work:work-runtime:2.11.2"
val workRuntimeSha256 = "7ed55d308f72d274bad72b224d568f70ae82b968de40aea31465688fb5c08d5c"
val workRuntimeRoomCompileCoordinate = "androidx.room:room-runtime:2.7.0"

data class MihomoGeodataBuildArtifact(
    val destinationName: String,
    val sourceName: String,
    val size: Long,
    val sha256: String,
)

fun File.sha256Hex(): String =
    inputStream().buffered().use { input ->
        val digest = MessageDigest.getInstance("SHA-256")
        val buffer = ByteArray(DEFAULT_BUFFER_SIZE)
        while (true) {
            val count = input.read(buffer)
            if (count < 0) break
            digest.update(buffer, 0, count)
        }
        digest.digest().joinToString("") { byte ->
            (byte.toInt() and 0xff).toString(16).padStart(2, '0')
        }
    }

val mihomoGeodataLockFile = file("src/main/assets/mihomo/geodata-lock.properties")
if (!mihomoGeodataLockFile.isFile) {
    throw GradleException("Mihomo geodata lock is missing: $mihomoGeodataLockFile")
}
val mihomoGeodataLock = Properties().apply {
    mihomoGeodataLockFile.inputStream().use(::load)
}
if (mihomoGeodataLock.getProperty("format") != "1") {
    throw GradleException("Unsupported Mihomo geodata lock format")
}
val mihomoGeodataRevision =
    mihomoGeodataLock.getProperty("revision")?.takeIf { value ->
        Regex("[0-9a-f]{40}").matches(value)
    } ?: throw GradleException("Mihomo geodata lock has an invalid revision")
val mihomoGeodataBaseUrl =
    mihomoGeodataLock.getProperty("base_url")?.trim()?.removeSuffix("/")
        ?.takeIf { value -> value.contains("@$mihomoGeodataRevision") }
        ?: throw GradleException("Mihomo geodata lock base_url is not pinned to its revision")
val requiredMihomoGeodataNames = setOf("GeoSite.dat", "geoip.metadb", "GeoIP.dat")
val configuredMihomoGeodataNames =
    mihomoGeodataLock
        .getProperty("artifacts")
        ?.split(',')
        ?.map(String::trim)
        ?.filter(String::isNotEmpty)
        ?.toSet()
        ?: emptySet()
if (configuredMihomoGeodataNames != requiredMihomoGeodataNames) {
    throw GradleException(
        "Mihomo geodata lock must contain exactly: " +
            requiredMihomoGeodataNames.sorted().joinToString(", "),
    )
}
val mihomoGeodataArtifacts =
    configuredMihomoGeodataNames.sorted().map { destinationName ->
        val sourceName =
            mihomoGeodataLock.getProperty("$destinationName.source")
                ?.takeIf { value -> Regex("[A-Za-z0-9._-]+").matches(value) }
                ?: throw GradleException("Mihomo geodata source is invalid for $destinationName")
        val size =
            mihomoGeodataLock.getProperty("$destinationName.size")?.toLongOrNull()
                ?.takeIf { value -> value > 0L }
                ?: throw GradleException("Mihomo geodata size is invalid for $destinationName")
        val sha256 =
            mihomoGeodataLock.getProperty("$destinationName.sha256")
                ?.lowercase()
                ?.takeIf { value -> Regex("[0-9a-f]{64}").matches(value) }
                ?: throw GradleException("Mihomo geodata SHA-256 is invalid for $destinationName")
        MihomoGeodataBuildArtifact(destinationName, sourceName, size, sha256)
    }
val mihomoGeodataLicenseUrl =
    mihomoGeodataLock.getProperty("license_url")
        ?.takeIf { value -> value.startsWith("https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/") }
        ?: throw GradleException("Mihomo geodata license URL is invalid")
val mihomoGeodataLicenseSize =
    mihomoGeodataLock.getProperty("license_size")?.toLongOrNull()
        ?.takeIf { value -> value > 0L }
        ?: throw GradleException("Mihomo geodata license size is invalid")
val mihomoGeodataLicenseSha256 =
    mihomoGeodataLock.getProperty("license_sha256")
        ?.lowercase()
        ?.takeIf { value -> Regex("[0-9a-f]{64}").matches(value) }
        ?: throw GradleException("Mihomo geodata license SHA-256 is invalid")
val generatedMihomoGeodataAssets =
    layout.buildDirectory.dir("generated/netpilot-mihomo-geodata-assets")
val privateYamlInput = providers.environmentVariable("NETPILOT_PRIVATE_YAML")
val generatedPrivateYamlTestAssets =
    layout.buildDirectory.dir("generated/netpilot-private-yaml-test-assets")

val releaseSigningVariables =
    listOf(
        "NETPILOT_ANDROID_KEYSTORE",
        "NETPILOT_ANDROID_STORE_PASSWORD",
        "NETPILOT_ANDROID_KEY_ALIAS",
        "NETPILOT_ANDROID_KEY_PASSWORD",
        "NETPILOT_ANDROID_CERT_SHA256",
    )
val releaseSigningValues =
    releaseSigningVariables.associateWith { name ->
        providers.environmentVariable(name).orNull.orEmpty()
    }
val missingReleaseSigningVariables =
    releaseSigningVariables.filter { name -> releaseSigningValues.getValue(name).isBlank() }
val releaseSigningComplete = missingReleaseSigningVariables.isEmpty()

fun selectRequiredAarCoordinate(
    label: String,
    propertyName: String,
    environmentName: String,
    supportedValues: Set<String>,
): String {
    val propertyValue = providers.gradleProperty(propertyName).orNull?.trim()
    val environmentValue = providers.environmentVariable(environmentName).orNull?.trim()
    if (propertyValue != null && propertyValue.isEmpty()) {
        throw GradleException("$propertyName must not be blank")
    }
    if (environmentValue != null && environmentValue.isEmpty()) {
        throw GradleException("$environmentName must not be blank")
    }
    if (propertyValue != null && environmentValue != null && propertyValue != environmentValue) {
        throw GradleException(
            "Conflicting NetPilot AAR $label selectors: " +
                "$propertyName=$propertyValue and $environmentName=$environmentValue",
        )
    }
    val selected =
        propertyValue ?: environmentValue ?: throw GradleException(
            "NetPilot AAR $label is required. Set -P$propertyName=<value> for direct Gradle " +
                "commands or $environmentName=<value> for Flutter commands. " +
                "Supported values: ${supportedValues.sorted().joinToString(", ")}",
        )
    if (selected !in supportedValues) {
        throw GradleException(
            "Unsupported NetPilot AAR $label '$selected'; expected one of: " +
                supportedValues.sorted().joinToString(", "),
        )
    }
    return selected
}

val netpilotAarAbi =
    selectRequiredAarCoordinate(
        label = "ABI",
        propertyName = "netpilotAarAbi",
        environmentName = "NETPILOT_ANDROID_AAR_ABI",
        supportedValues = setOf("arm64-v8a", "x86_64"),
    )
val netpilotAarVariant =
    selectRequiredAarCoordinate(
        label = "variant",
        propertyName = "netpilotAarVariant",
        environmentName = "NETPILOT_ANDROID_AAR_VARIANT",
        supportedValues = setOf("full", "standard"),
    )
val netpilotAarFile = file("libs/netpilot-$netpilotAarVariant-$netpilotAarAbi.aar")
val netpilotAarMakeTarget =
    when ("$netpilotAarVariant/$netpilotAarAbi") {
        "standard/arm64-v8a" -> "android-aar-arm64"
        "standard/x86_64" -> "android-aar-x64"
        "full/arm64-v8a" -> "android-aar-full-arm64"
        "full/x86_64" -> "android-aar-full-x64"
        else -> error("validated NetPilot AAR coordinate has no Make target")
    }
if (!netpilotAarFile.isFile) {
    throw GradleException(
        "Selected NetPilot AAR does not exist: $netpilotAarFile. " +
            "Build it first with make $netpilotAarMakeTarget.",
    )
}
if (Files.isSymbolicLink(netpilotAarFile.toPath())) {
    throw GradleException("Selected NetPilot AAR must not be a symbolic link: $netpilotAarFile")
}
val repositoryRoot = rootProject.projectDir.resolve("../../..").canonicalFile
val netpilotAarVerifier = repositoryRoot.resolve("scripts/assert_android_aar_contract.py")
if (!netpilotAarVerifier.isFile) {
    throw GradleException("NetPilot AAR contract verifier is missing: $netpilotAarVerifier")
}

android {
    namespace = "app.netpilot.android"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = "29.0.14206865"

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        applicationId = "app.netpilot.android"
        minSdk = flutter.minSdkVersion
        targetSdk = flutter.targetSdkVersion
        versionCode = flutter.versionCode
        versionName = flutter.versionName
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    signingConfigs {
        if (releaseSigningComplete) {
            create("release") {
                storeFile = file(releaseSigningValues.getValue("NETPILOT_ANDROID_KEYSTORE"))
                storePassword = releaseSigningValues.getValue("NETPILOT_ANDROID_STORE_PASSWORD")
                keyAlias = releaseSigningValues.getValue("NETPILOT_ANDROID_KEY_ALIAS")
                keyPassword = releaseSigningValues.getValue("NETPILOT_ANDROID_KEY_PASSWORD")
                storeType = providers.environmentVariable("NETPILOT_ANDROID_KEYSTORE_TYPE").orNull ?: "JKS"
            }
        }
    }

    buildTypes {
        release {
            // Never fall back to the debug certificate. Release tasks are rejected
            // below unless all external signing inputs are present.
            signingConfig = signingConfigs.findByName("release")
            isDebuggable = false
            isJniDebuggable = false
            proguardFile(file("src/main/proguard-netpilot.pro"))
        }
    }

    packaging {
        jniLibs {
            // Compress native libraries for the downloadable ARM64 APK only.
            useLegacyPackaging = providers.gradleProperty("netpilotCompactApk").orNull == "true"
        }
    }

    sourceSets {
        getByName("main") {
            assets.srcDir(generatedMihomoGeodataAssets.get().asFile)
        }
        getByName("androidTest") {
            java.srcDir("src/testSupport/java")
            assets.srcDir("../../../../fixtures/mihomo")
            assets.srcDir(generatedPrivateYamlTestAssets.get().asFile)
        }
        getByName("test") {
            java.srcDir("src/testSupport/java")
        }
    }
}

// Test JVMs do not inherit org.gradle.jvmargs from the bounded build daemon.
tasks.withType<Test>().configureEach {
    maxParallelForks = 1
    maxHeapSize = "512m"
    jvmArgs(
        "-XX:MaxMetaspaceSize=512m",
        "-XX:ReservedCodeCacheSize=256m",
        "-XX:ActiveProcessorCount=2",
    )
}

val prepareMihomoGeodataAssets = tasks.register("prepareMihomoGeodataAssets") {
    group = "build setup"
    description =
        "Materialize checksum-pinned Mihomo geodata as APK assets; runtime startup stays offline."
    inputs.file(mihomoGeodataLockFile)
    outputs.dir(generatedMihomoGeodataAssets)

    doLast {
        val outputRoot = generatedMihomoGeodataAssets.get().asFile.resolve("mihomo")
        val cacheRoot =
            gradle.gradleUserHomeDir.resolve(
                "caches/netpilot/mihomo-geodata/$mihomoGeodataRevision",
            )
        check(cacheRoot.isDirectory || cacheRoot.mkdirs()) {
            "Cannot create Mihomo geodata cache: $cacheRoot"
        }
        if (outputRoot.exists() && !outputRoot.deleteRecursively()) {
            throw GradleException("Cannot reset generated Mihomo geodata assets: $outputRoot")
        }
        check(outputRoot.isDirectory || outputRoot.mkdirs()) {
            "Cannot create generated Mihomo geodata asset directory: $outputRoot"
        }

        fun isExpected(file: File, expectedSize: Long, expectedSha256: String): Boolean =
            file.isFile &&
                !Files.isSymbolicLink(file.toPath()) &&
                file.length() == expectedSize &&
                file.sha256Hex() == expectedSha256

        fun downloadToCache(
            url: String,
            cacheFile: File,
            expectedSize: Long,
            expectedSha256: String,
        ) {
            if (isExpected(cacheFile, expectedSize, expectedSha256)) return
            if (cacheFile.exists() && !cacheFile.delete()) {
                throw GradleException("Cannot replace invalid Mihomo geodata cache file: $cacheFile")
            }

            val temporary = File.createTempFile(".${cacheFile.name}.", ".tmp", cacheRoot)
            try {
                val connection = URI(url).toURL().openConnection().apply {
                    connectTimeout = 20_000
                    readTimeout = 120_000
                    setRequestProperty("User-Agent", "NetPilot-Android-build/$mihomoGeodataRevision")
                }
                connection.getInputStream().buffered().use { input ->
                    temporary.outputStream().buffered().use { output -> input.copyTo(output) }
                }
                if (!isExpected(temporary, expectedSize, expectedSha256)) {
                    throw GradleException(
                        "Downloaded Mihomo geodata failed size/SHA-256 verification: $url",
                    )
                }
                try {
                    Files.move(
                        temporary.toPath(),
                        cacheFile.toPath(),
                        StandardCopyOption.ATOMIC_MOVE,
                    )
                } catch (_: java.nio.file.AtomicMoveNotSupportedException) {
                    Files.move(temporary.toPath(), cacheFile.toPath())
                }
            } catch (error: Exception) {
                throw GradleException(
                    "Cannot materialize pinned Mihomo geodata from $url; " +
                        "the VPN runtime will never download this file on first start",
                    error,
                )
            } finally {
                if (temporary.exists()) temporary.delete()
            }
        }

        fun materialize(
            destinationName: String,
            url: String,
            expectedSize: Long,
            expectedSha256: String,
        ) {
            val cacheFile = cacheRoot.resolve("$expectedSha256-$destinationName")
            downloadToCache(url, cacheFile, expectedSize, expectedSha256)
            val outputFile = outputRoot.resolve(destinationName)
            Files.copy(
                cacheFile.toPath(),
                outputFile.toPath(),
                StandardCopyOption.REPLACE_EXISTING,
            )
            if (!isExpected(outputFile, expectedSize, expectedSha256)) {
                throw GradleException("Generated Mihomo geodata asset is inconsistent: $outputFile")
            }
        }

        mihomoGeodataArtifacts.forEach { artifact ->
            materialize(
                artifact.destinationName,
                "$mihomoGeodataBaseUrl/${artifact.sourceName}",
                artifact.size,
                artifact.sha256,
            )
        }
        materialize(
            "meta-rules-dat-LICENSE.txt",
            mihomoGeodataLicenseUrl,
            mihomoGeodataLicenseSize,
            mihomoGeodataLicenseSha256,
        )
    }
}

val preparePrivateYamlTestAsset = tasks.register("preparePrivateYamlTestAsset") {
    group = "build setup"
    description =
        "Stage one explicitly supplied private YAML for androidTest only; normal builds stage none."
    outputs.dir(generatedPrivateYamlTestAssets)
    outputs.upToDateWhen { false }

    doLast {
        val outputRoot = generatedPrivateYamlTestAssets.get().asFile
        if (outputRoot.exists() && !outputRoot.deleteRecursively()) {
            throw GradleException("Cannot reset generated private YAML test assets")
        }
        if (!outputRoot.mkdirs()) {
            throw GradleException("Cannot create generated private YAML test asset directory")
        }

        val configuredPath = privateYamlInput.orNull?.trim().orEmpty()
        if (configuredPath.isEmpty()) return@doLast
        val input = File(configuredPath)
        if (!input.isAbsolute || !input.isFile || Files.isSymbolicLink(input.toPath())) {
            throw GradleException(
                "NETPILOT_PRIVATE_YAML must be an absolute regular non-symbolic file",
            )
        }
        if (input.extension.lowercase() !in setOf("yaml", "yml")) {
            throw GradleException("NETPILOT_PRIVATE_YAML must select a .yaml or .yml file")
        }
        Files.copy(
            input.toPath(),
            outputRoot.resolve("clash-meta-android.yaml").toPath(),
            StandardCopyOption.REPLACE_EXISTING,
        )
    }
}

val validateReleaseSigning = tasks.register("validateReleaseSigning") {
    group = "verification"
    description = "Fail unless release signing inputs are complete and the keystore exists."
    doLast {
        if (!releaseSigningComplete) {
            throw GradleException(
                "Release signing is required; missing environment variables: " +
                    missingReleaseSigningVariables.joinToString(", "),
            )
        }
        val configuredKeystore = releaseSigningValues.getValue("NETPILOT_ANDROID_KEYSTORE")
        if (!File(configuredKeystore).isAbsolute) {
            throw GradleException("NETPILOT_ANDROID_KEYSTORE must be an absolute path")
        }
        val keystore = file(configuredKeystore)
        if (!keystore.isFile) {
            throw GradleException("Release keystore does not exist or is not a file: $keystore")
        }
        val keystorePath = keystore.toPath()
        if (Files.isSymbolicLink(keystorePath)) {
            throw GradleException("Release keystore must not be a symbolic link: $keystore")
        }
        try {
            val insecurePermissions =
                setOf(
                    PosixFilePermission.GROUP_READ,
                    PosixFilePermission.GROUP_WRITE,
                    PosixFilePermission.GROUP_EXECUTE,
                    PosixFilePermission.OTHERS_READ,
                    PosixFilePermission.OTHERS_WRITE,
                    PosixFilePermission.OTHERS_EXECUTE,
                )
            val actualPermissions = Files.getPosixFilePermissions(keystorePath)
            if (actualPermissions.any(insecurePermissions::contains)) {
                throw GradleException(
                    "Release keystore must not be accessible by group or other users: $keystore",
                )
            }
        } catch (_: UnsupportedOperationException) {
            // Non-POSIX hosts do not expose Unix mode bits; signing still checks
            // the concrete file, private-key entry, certificate, and pin.
        }
        val storeType = providers.environmentVariable("NETPILOT_ANDROID_KEYSTORE_TYPE").orNull ?: "JKS"
        val storePassword = releaseSigningValues.getValue("NETPILOT_ANDROID_STORE_PASSWORD")
        val keyAlias = releaseSigningValues.getValue("NETPILOT_ANDROID_KEY_ALIAS")
        val keyPassword = releaseSigningValues.getValue("NETPILOT_ANDROID_KEY_PASSWORD")
        val expectedCertificate =
            releaseSigningValues
                .getValue("NETPILOT_ANDROID_CERT_SHA256")
                .filterNot { character -> character == ':' || character.isWhitespace() }
                .lowercase()
        if (!Regex("[0-9a-f]{64}").matches(expectedCertificate)) {
            throw GradleException(
                "NETPILOT_ANDROID_CERT_SHA256 must contain exactly 64 hexadecimal characters",
            )
        }

        val keyStore = KeyStore.getInstance(storeType)
        keystore.inputStream().use { input ->
            keyStore.load(input, storePassword.toCharArray())
        }
        if (!keyStore.isKeyEntry(keyAlias)) {
            throw GradleException("Release key alias is missing or is not a private-key entry: $keyAlias")
        }
        val privateKey = keyStore.getKey(keyAlias, keyPassword.toCharArray())
        if (privateKey !is PrivateKey) {
            throw GradleException("Release key alias does not contain a private key: $keyAlias")
        }
        val certificate = keyStore.getCertificate(keyAlias) as? X509Certificate
            ?: throw GradleException("Release key alias does not contain an X.509 certificate: $keyAlias")
        certificate.checkValidity()
        val actualCertificate =
            MessageDigest
                .getInstance("SHA-256")
                .digest(certificate.encoded)
                .joinToString("") { byte ->
                    (byte.toInt() and 0xff).toString(16).padStart(2, '0')
                }
        if (actualCertificate != expectedCertificate) {
            throw GradleException(
                "Release certificate SHA-256 does not match NETPILOT_ANDROID_CERT_SHA256",
            )
        }
        val certificateSubject = certificate.subjectX500Principal.name
        if (certificateSubject.contains("Android Debug", ignoreCase = true)) {
            throw GradleException("Android Debug certificates are forbidden for release builds")
        }
    }
}

tasks.configureEach {
    val isReleaseTask = name.contains("release", ignoreCase = true)
    // Gradle wires the aggregate `clean` task to variant-specific tasks such as
    // `externalNativeBuildCleanRelease`. Deleting stale outputs is safe without signing authority;
    // every non-clean release task must still fail closed through the validator below.
    val isReleaseCleanup = name.contains("clean", ignoreCase = true)
    if (name != validateReleaseSigning.name && isReleaseTask && !isReleaseCleanup) {
        dependsOn(validateReleaseSigning)
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

flutter {
    source = "../.."
}

// An artifact-bound input for the Preview distribution bundle. This task only
// reads the selected application's runtime graph; test dependencies are excluded.
tasks.register("exportDebugRuntimeInventory") {
    group = "verification"
    description = "Export exact Debug runtime artifacts and dependency edges for the Preview SBOM."
    val selectedApk = providers.gradleProperty("netpilotInventoryApk").map(::File).orElse(
        repositoryRoot.resolve(
            "ui/flutter/build/app/outputs/flutter-apk/" +
                if (netpilotAarAbi == "arm64-v8a") "app-arm64-v8a-debug.apk" else "app-debug.apk",
        ),
    )
    val destination = layout.buildDirectory.file("outputs/netpilot/debug-runtime-inventory.json")
    inputs.file(selectedApk)
    inputs.file(netpilotAarFile)
    outputs.file(destination)
    // The source identity includes all uncommitted build inputs, beyond this task's files.
    outputs.upToDateWhen { false }
    doLast {
        val expectedPlatform = when (netpilotAarAbi) {
            "arm64-v8a" -> "android-arm64"
            "x86_64" -> "android-x64"
            else -> error("Preview inventory requires one explicitly selected ABI")
        }
        check(providers.gradleProperty("target-platform").orNull == expectedPlatform) {
            "Runtime inventory requires -Ptarget-platform=$expectedPlatform to match the APK ABI"
        }
        val apk = selectedApk.get().canonicalFile
        check(apk.isFile && !Files.isSymbolicLink(selectedApk.get().toPath())) {
            "A regular built Debug APK is required for the runtime inventory"
        }
        val sourceIdentity = providers.exec {
            workingDir(repositoryRoot)
            environment("PYTHONDONTWRITEBYTECODE", "1")
            commandLine(
                "python3", "-c",
                "from pathlib import Path; from scripts.android_debug_build_evidence import " +
                    "canonical_source_identity; print(canonical_source_identity(Path.cwd()).sha256)",
            )
        }.standardOutput.asText.get().trim()
        check(Regex("[0-9a-f]{64}").matches(sourceIdentity)) { "Invalid build source identity" }
        val runtime = configurations.getByName("debugRuntimeClasspath")
        val resolution = runtime.incoming.resolutionResult
        val rootId = resolution.rootComponent.get().id
        fun componentKey(id: ComponentIdentifier): String = when {
            id == rootId -> "app"
            id is ModuleComponentIdentifier -> "maven:${id.group}:${id.module}:${id.version}"
            id is ProjectComponentIdentifier -> "project:${id.projectPath}"
            else -> error("Unsupported runtime dependency identity")
        }
        val components = sortedMapOf<String, MutableMap<String, Any>>()
        val edges = sortedMapOf<String, MutableSet<String>>()
        for (component in resolution.allComponents) {
            val id = componentKey(component.id)
            val module = component.id as? ModuleComponentIdentifier
            components[id] = mutableMapOf<String, Any>(
                "id" to id,
                "kind" to if (id == "app") "application" else "resolution-metadata",
                "name" to (module?.module ?: if (id == "app") "NetPilot" else id),
                "artifacts" to mutableListOf<Map<String, Any>>(),
            ).apply {
                if (module != null) {
                    put("group", module.group)
                    put("version", module.version)
                }
            }
            edges[id] = component.dependencies.filterIsInstance<ResolvedDependencyResult>()
                .map { componentKey(it.selected.id) }.toSortedSet()
        }
        for (artifact in runtime.incoming.artifacts.artifacts.sortedBy { it.file.name }) {
            val file = artifact.file
            check(file.isFile && !Files.isSymbolicLink(file.toPath())) { "Runtime artifact is not a regular file" }
            val hash = file.sha256Hex()
            val componentId = artifact.id.componentIdentifier
            val id = if (componentId is ModuleComponentIdentifier || componentId is ProjectComponentIdentifier) {
                componentKey(componentId)
            } else {
                "file:sha256:$hash"
            }
            val record = components.getOrPut(id) {
                mutableMapOf(
                    "id" to id, "kind" to "file", "name" to file.name,
                    "artifacts" to mutableListOf<Map<String, Any>>(),
                )
            }
            if (record["kind"] == "resolution-metadata") record["kind"] = "module"
            @Suppress("UNCHECKED_CAST")
            val artifacts = record["artifacts"] as MutableList<Map<String, Any>>
            artifacts.add(mapOf("path" to file.canonicalPath, "sha256" to hash, "size" to file.length()))
            edges.getOrPut(id) { sortedSetOf() }
            if (id.startsWith("file:")) edges.getOrPut("app") { sortedSetOf() }.add(id)
        }
        val report = mapOf(
            "schema" to "netpilot.android-runtime-inventory.v1",
            "source_sha256" to sourceIdentity,
            "apk_sha256" to apk.sha256Hex(),
            "abi" to netpilotAarAbi, "aar_variant" to netpilotAarVariant,
            "target_platform" to expectedPlatform,
            "variant" to "debug", "build_type" to "debug",
            "components" to components.values.toList(),
            "dependencies" to edges.map { (ref, children) -> mapOf("ref" to ref, "dependsOn" to children.toList()) },
        )
        val output = destination.get().asFile
        output.parentFile.mkdirs()
        val temporary = output.resolveSibling(output.name + ".tmp")
        temporary.writeText(JsonOutput.prettyPrint(JsonOutput.toJson(report)) + "\n")
        Files.move(temporary.toPath(), output.toPath(), StandardCopyOption.REPLACE_EXISTING)
        println("android_runtime_inventory=written")
        println("android_runtime_inventory_components=${components.size}")
    }
}

val bridgeProtobufLiteRuntime by configurations.creating {
    isCanBeConsumed = false
    isCanBeResolved = true
    isTransitive = false
}

val durableRecoveryWorkRuntime by configurations.creating {
    isCanBeConsumed = false
    isCanBeResolved = true
    isTransitive = false
}

dependencies {
    implementation(files(netpilotAarFile))
    implementation(protobufLiteRuntimeCoordinate)
    implementation(workRuntimeCoordinate)
    implementation("com.squareup.okhttp3:okhttp:4.12.0")
    // WorkManager declares Room as runtime-only; the debug evidence probe reads its system-ID DAO.
    debugCompileOnly(workRuntimeRoomCompileCoordinate)
    add(bridgeProtobufLiteRuntime.name, protobufLiteRuntimeCoordinate)
    add(durableRecoveryWorkRuntime.name, workRuntimeCoordinate)
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20260522")
    testImplementation("com.squareup.okhttp3:mockwebserver:4.12.0")
    testImplementation("com.squareup.okhttp3:okhttp-tls:4.12.0")
    androidTestImplementation("androidx.test.ext:junit:1.3.0")
    androidTestImplementation("androidx.test:runner:1.7.0")
}

val verifyNetpilotAarContract = tasks.register<Exec>("verifyNetpilotAarContract") {
    group = "verification"
    description = "Verify the selected ABI-specific gomobile AAR before Android compilation."
    inputs.file(netpilotAarFile)
    inputs.property("expectedAbi", netpilotAarAbi)
    commandLine(
        "python3",
        netpilotAarVerifier.absolutePath,
        "--aar",
        netpilotAarFile.absolutePath,
        "--expected-abi",
        netpilotAarAbi,
    )
}

val verifyBridgeProtobufLiteRuntime = tasks.register("verifyBridgeProtobufLiteRuntime") {
    group = "verification"
    description = "Verify the pinned protobuf Java lite runtime artifact before Android compilation."
    inputs.files(bridgeProtobufLiteRuntime)
    doLast {
        val artifacts = bridgeProtobufLiteRuntime.resolve().toList()
        if (artifacts.size != 1) {
            throw GradleException(
                "Expected exactly one protobuf Java lite runtime artifact, found ${artifacts.size}",
            )
        }
        val actualSha256 =
            MessageDigest
                .getInstance("SHA-256")
                .digest(artifacts.single().readBytes())
                .joinToString("") { byte ->
                    (byte.toInt() and 0xff).toString(16).padStart(2, '0')
                }
        if (actualSha256 != protobufLiteRuntimeSha256) {
            throw GradleException(
                "protobuf Java lite runtime SHA-256 mismatch for $protobufLiteRuntimeCoordinate",
            )
        }
    }
}

val verifyDurableRecoveryWorkRuntime = tasks.register("verifyDurableRecoveryWorkRuntime") {
    group = "verification"
    description = "Verify the pinned WorkManager runtime artifact before Android compilation."
    inputs.files(durableRecoveryWorkRuntime)
    doLast {
        val artifacts = durableRecoveryWorkRuntime.resolve().toList()
        if (artifacts.size != 1) {
            throw GradleException(
                "Expected exactly one WorkManager runtime artifact, found ${artifacts.size}",
            )
        }
        val actualSha256 =
            MessageDigest
                .getInstance("SHA-256")
                .digest(artifacts.single().readBytes())
                .joinToString("") { byte ->
                    (byte.toInt() and 0xff).toString(16).padStart(2, '0')
                }
        if (actualSha256 != workRuntimeSha256) {
            throw GradleException(
                "WorkManager runtime SHA-256 mismatch for $workRuntimeCoordinate",
            )
        }
    }
}

tasks.configureEach {
    if (name == "preBuild") {
        dependsOn(prepareMihomoGeodataAssets)
        dependsOn(preparePrivateYamlTestAsset)
        dependsOn(verifyNetpilotAarContract)
        dependsOn(verifyBridgeProtobufLiteRuntime)
        dependsOn(verifyDurableRecoveryWorkRuntime)
    }
}
