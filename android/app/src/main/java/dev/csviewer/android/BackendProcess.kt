package dev.csviewer.android

import android.content.Context
import android.util.Log
import java.io.BufferedReader
import java.io.File
import java.io.InputStreamReader

class BackendProcess private constructor(
    private val process: Process,
    val handshake: Handshake,
) {
    val baseUrl: String
        get() = "http://127.0.0.1:${handshake.port}/"

    fun close() {
        process.destroy()
        try {
            if (!process.waitFor(3, java.util.concurrent.TimeUnit.SECONDS)) {
                process.destroyForcibly()
            }
        } catch (_: InterruptedException) {
            process.destroyForcibly()
            Thread.currentThread().interrupt()
        }
    }

    companion object {
        private const val TAG = "CsviewerBackend"
        private const val READY_TAG = "CsviewerAndroid"
        private const val HANDSHAKE_TIMEOUT_MS = 20_000L

        fun start(context: Context): BackendProcess {
            val nativeDir = File(context.applicationInfo.nativeLibraryDir)
            val filesDir = context.filesDir
            val cacheDir = context.cacheDir
            val externalFilesDir = context.getExternalFilesDir(null)

            val backend = File(nativeDir, "libcsviewer.so")
            val ffmpeg = File(nativeDir, "libffmpeg.so")
            val ffprobe = File(nativeDir, "libffprobe.so")
            require(backend.isFile) { "missing backend binary: ${backend.absolutePath}" }
            require(ffmpeg.isFile) { "missing ffmpeg binary: ${ffmpeg.absolutePath}" }
            require(ffprobe.isFile) { "missing ffprobe binary: ${ffprobe.absolutePath}" }

            val command = buildCommand(backend, filesDir, cacheDir, externalFilesDir, ffmpeg, ffprobe)
            Log.i(READY_TAG, "starting backend: ${command.joinToString(" ")}")

            val builder = ProcessBuilder(command).redirectErrorStream(false)
            builder.environment().apply {
                put("HOME", filesDir.absolutePath)
                put("TMPDIR", cacheDir.absolutePath)
                put("LD_LIBRARY_PATH", nativeDir.absolutePath)
            }

            val process = builder.start()
            Thread({
                process.errorStream.bufferedReader().useLines { lines ->
                    lines.forEach { line -> Log.i(TAG, line) }
                }
            }, "csviewer-stderr").apply {
                isDaemon = true
                start()
            }

            val line = readHandshakeLine(process)
            if (line == null) {
                process.destroy()
                throw IllegalStateException("backend exited before writing a handshake")
            }

            val handshake = Handshake.parse(line)
            Log.i(READY_TAG, "SERVER_PORT=${handshake.port}")
            return BackendProcess(process, handshake)
        }

        internal fun buildCommand(
            backend: File,
            filesDir: File,
            cacheDir: File,
            externalFilesDir: File?,
            ffmpeg: File,
            ffprobe: File,
        ): List<String> {
            val args = mutableListOf(
                backend.absolutePath,
                "serve",
                "--host",
                "127.0.0.1",
                "--port",
                "0",
                "--open=false",
                "--cache-dir",
                cacheDir.absolutePath,
                "--ffmpeg",
                ffmpeg.absolutePath,
                "--ffprobe",
                ffprobe.absolutePath,
                "--log-level",
                "info",
                "--exit-on-stdin-close",
            )

            listOfNotNull(filesDir, cacheDir, externalFilesDir)
                .map { it.absolutePath }
                .distinct()
                .forEach { root ->
                    args += "--allow-root"
                    args += root
                }

            return args
        }

        private fun readHandshakeLine(process: Process): String? {
            val reader = BufferedReader(InputStreamReader(process.inputStream))
            var line: String? = null
            val thread = Thread({
                line = reader.readLine()
            }, "csviewer-handshake").apply {
                isDaemon = true
                start()
            }

            thread.join(HANDSHAKE_TIMEOUT_MS)
            if (thread.isAlive) {
                process.destroyForcibly()
                throw IllegalStateException("timed out waiting for the backend handshake")
            }
            return line
        }
    }
}
