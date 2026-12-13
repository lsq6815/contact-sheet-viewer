package dev.csviewer.android

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Intent
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.util.Log
import android.view.Gravity
import android.view.View
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.view.WindowInsets
import android.webkit.CookieManager
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.TextView

class MainActivity : Activity() {
    private lateinit var webView: WebView
    private lateinit var loadingView: LinearLayout
    private lateinit var progressView: ProgressBar
    private lateinit var statusView: TextView
    private var fileChooserCallback: ValueCallback<Array<Uri>>? = null
    private var webViewConfigured = false

    @Volatile
    private var backend: BackendProcess? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (BuildConfig.DEBUG) {
            WebView.setWebContentsDebuggingEnabled(true)
        }
        setContentView(createContentView())
        startBackend()
    }

    private fun createContentView(): FrameLayout {
        webView = WebView(this).apply {
            setBackgroundColor(Color.BLACK)
            visibility = View.INVISIBLE
        }

        progressView = ProgressBar(this).apply {
            isIndeterminate = true
        }
        statusView = TextView(this).apply {
            setTextColor(Color.LTGRAY)
            textSize = 14f
            gravity = Gravity.CENTER
            text = getString(R.string.starting)
            setPadding(48, 24, 48, 0)
        }
        loadingView = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            setBackgroundColor(Color.BLACK)
            addView(progressView, LinearLayout.LayoutParams(WRAP_CONTENT, WRAP_CONTENT))
            addView(statusView, LinearLayout.LayoutParams(WRAP_CONTENT, WRAP_CONTENT))
        }

        return FrameLayout(this).apply {
            addView(webView, FrameLayout.LayoutParams(MATCH_PARENT, MATCH_PARENT))
            addView(loadingView, FrameLayout.LayoutParams(MATCH_PARENT, MATCH_PARENT))
            setOnApplyWindowInsetsListener { view, insets ->
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                    val bars = insets.getInsets(WindowInsets.Type.systemBars())
                    view.setPadding(bars.left, bars.top, bars.right, bars.bottom)
                } else {
                    @Suppress("DEPRECATION")
                    view.setPadding(
                        insets.systemWindowInsetLeft,
                        insets.systemWindowInsetTop,
                        insets.systemWindowInsetRight,
                        insets.systemWindowInsetBottom,
                    )
                }
                insets
            }
        }
    }

    private fun startBackend() {
        Thread({
            try {
                val started = BackendProcess.start(applicationContext)
                if (isFinishing || isDestroyed) {
                    started.close()
                    return@Thread
                }
                backend = started
                runOnUiThread { showWebView(started.baseUrl) }
            } catch (error: Throwable) {
                Log.e(TAG, "failed to start the local backend", error)
                runOnUiThread { showError(error) }
            }
        }, "csviewer-start").start()
    }

    private fun showWebView(url: String) {
        if (isFinishing || isDestroyed) {
            return
        }
        configureWebView()
        webView.loadUrl(url)
        webView.visibility = View.VISIBLE
        loadingView.visibility = View.GONE
    }

    private fun showError(error: Throwable) {
        if (isFinishing || isDestroyed) {
            return
        }
        progressView.visibility = View.GONE
        loadingView.visibility = View.VISIBLE
        statusView.text = getString(R.string.backend_failed, error.message ?: error.javaClass.simpleName)
    }

    private fun configureWebView() {
        if (webViewConfigured) {
            return
        }
        webViewConfigured = true

        CookieManager.getInstance().apply {
            setAcceptCookie(true)
            setAcceptThirdPartyCookies(webView, false)
        }

        webView.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            mediaPlaybackRequiresUserGesture = false
            allowFileAccess = false
            allowContentAccess = true
            setSupportZoom(true)
            builtInZoomControls = true
            displayZoomControls = false
            useWideViewPort = true
            loadWithOverviewMode = false
            mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            javaScriptCanOpenWindowsAutomatically = false
        }

        webView.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                val url = request.url
                return when (url.scheme) {
                    "http", "https" -> false
                    else -> {
                        startActivity(Intent(Intent.ACTION_VIEW, url))
                        true
                    }
                }
            }
        }

        webView.webChromeClient = object : WebChromeClient() {
            override fun onShowFileChooser(
                webView: WebView?,
                filePathCallback: ValueCallback<Array<Uri>>?,
                fileChooserParams: FileChooserParams?,
            ): Boolean {
                fileChooserCallback?.onReceiveValue(null)
                fileChooserCallback = filePathCallback

                val intent = fileChooserParams?.createIntent()
                    ?: Intent(Intent.ACTION_GET_CONTENT).apply { type = "*/*" }
                return try {
                    startActivityForResult(intent, REQUEST_FILE_CHOOSER)
                    true
                } catch (error: ActivityNotFoundException) {
                    Log.w(TAG, "no activity can handle the file chooser", error)
                    fileChooserCallback = null
                    false
                }
            }

            override fun onConsoleMessage(consoleMessage: android.webkit.ConsoleMessage): Boolean {
                Log.i(TAG, "console: ${consoleMessage.message()} (${consoleMessage.sourceId()}:${consoleMessage.lineNumber()})")
                return true
            }
        }
    }

    @Deprecated("Deprecated in Android API 33, still used by the framework WebView file chooser.")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        if (requestCode == REQUEST_FILE_CHOOSER) {
            val callback = fileChooserCallback
            fileChooserCallback = null
            callback?.onReceiveValue(
                WebChromeClient.FileChooserParams.parseResult(resultCode, data),
            )
            return
        }
        super.onActivityResult(requestCode, resultCode, data)
    }

    @Deprecated("Deprecated in Android API 33, kept for WebView back navigation.")
    override fun onBackPressed() {
        if (this::webView.isInitialized && webView.canGoBack()) {
            webView.goBack()
            return
        }
        super.onBackPressed()
    }

    override fun onDestroy() {
        fileChooserCallback?.onReceiveValue(null)
        fileChooserCallback = null
        if (this::webView.isInitialized) {
            webView.stopLoading()
            webView.destroy()
        }
        backend?.close()
        backend = null
        super.onDestroy()
    }

    companion object {
        private const val TAG = "CsviewerAndroid"
        private const val REQUEST_FILE_CHOOSER = 1001
    }
}
