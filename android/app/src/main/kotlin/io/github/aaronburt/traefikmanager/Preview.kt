package io.github.aaronburt.traefikmanager

import android.webkit.WebView
import androidx.compose.foundation.layout.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView

val PAGE_HTML = """<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{message}}</title>
<style>
  body { margin: 0; min-height: 100vh; display: grid; place-content: center; text-align: center; font-family: system-ui, sans-serif; color: #1a1d21; background: #f4f5f7; }
  h1 { margin: 0; font-size: 5rem; }
</style>
</head>
<body>
  <h1>{{status}}</h1>
  <p>{{message}}</p>
</body>
</html>
"""

private val MESSAGES = mapOf(
    400 to "Bad Request", 401 to "Unauthorized", 403 to "Forbidden", 404 to "Not Found", 429 to "Too Many Requests",
    500 to "Internal Server Error", 502 to "Bad Gateway", 503 to "Service Unavailable", 504 to "Gateway Timeout",
)

fun previewPage(html: String, codes: String): String {
    val code = Regex("[1-5]\\d\\d").find(codes)?.value?.toInt() ?: 503
    return html.replace("{{status}}", code.toString()).replace("{{message}}", MESSAGES[code] ?: "Error")
}

@Composable
fun PagePreview(html: String) {
    AndroidView(
        { context ->
            WebView(context).apply {
                settings.javaScriptEnabled = false
                settings.blockNetworkLoads = true
                settings.allowFileAccess = false
                settings.allowContentAccess = false
            }
        },
        Modifier.fillMaxWidth().height(320.dp),
    ) { it.loadDataWithBaseURL(null, html, "text/html", "utf-8", null) }
}
