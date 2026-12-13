package dev.csviewer.android

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class BackendCommandTest {
    private val nativeDir = File("/data/app/lib/arm64")
    private val filesDir = File("/data/user/0/dev.csviewer.android/files")
    private val cacheDir = File("/data/user/0/dev.csviewer.android/cache")
    private val externalDir = File("/storage/emulated/0/Android/data/dev.csviewer.android/files")

    @Test
    fun includesBackendToolsAndLifecycleFlags() {
        val command = command(externalDir)
        val args = command.drop(1)

        assertEquals(
            File(nativeDir, "libcsviewer.so").absolutePath,
            command.first(),
        )
        assertContainsSequence(args, listOf("serve", "--host", "127.0.0.1", "--port", "0"))
        assertContainsSequence(args, listOf("--ffmpeg", File(nativeDir, "libffmpeg.so").absolutePath))
        assertContainsSequence(args, listOf("--ffprobe", File(nativeDir, "libffprobe.so").absolutePath))
        assertContainsSequence(args, listOf("--cache-dir", cacheDir.absolutePath))
        assertTrue(args.contains("--exit-on-stdin-close"))
        assertTrue(args.contains("--open=false"))
    }

    @Test
    fun allowsTheAppDirectoriesOnlyOnce() {
        val command = command(externalDir)
        val roots = command.windowed(2)
            .filter { it.first() == "--allow-root" }
            .map { it.last() }

        assertEquals(listOf(filesDir.absolutePath, cacheDir.absolutePath, externalDir.absolutePath), roots)
    }

    @Test
    fun skipsMissingExternalStorage() {
        val command = command(null)
        val roots = command.windowed(2)
            .filter { it.first() == "--allow-root" }
            .map { it.last() }

        assertEquals(listOf(filesDir.absolutePath, cacheDir.absolutePath), roots)
        assertFalse(roots.contains("null"))
    }

    private fun command(external: File?): List<String> = BackendProcess.buildCommand(
        backend = File(nativeDir, "libcsviewer.so"),
        filesDir = filesDir,
        cacheDir = cacheDir,
        externalFilesDir = external,
        ffmpeg = File(nativeDir, "libffmpeg.so"),
        ffprobe = File(nativeDir, "libffprobe.so"),
    )

    private fun assertContainsSequence(args: List<String>, sequence: List<String>) {
        assertTrue("missing $sequence in $args", args.windowed(sequence.size).any { it == sequence })
    }
}
