package io.github.aaronburt.traefikmanager

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

@Composable
fun LogsScreen(m: Model) {
    var view by remember { mutableIntStateOf(0) }
    var level by remember { mutableStateOf("debug") }
    var status by remember { mutableStateOf("") }
    var query by remember { mutableStateOf("") }
    var paused by remember { mutableStateOf(false) }
    var open by remember { mutableStateOf("") }
    val requests = view == 1
    val path = "/api/logs/${if (requests) "requests" else "traefik"}?level=${if (requests) status else level}&q=${enc(query.trim())}"
    val r = remote(m, path, every = if (paused || open.isNotEmpty()) 0 else 5000)
    val answers = remember { mutableStateMapOf<String, Pair<String, Boolean>>() }
    val scope = rememberCoroutineScope()
    fun ask(question: String) {
        answers[question] = "Asking" to true
        scope.launch {
            answers[question] = try {
                val o = withContext(Dispatchers.IO) { m.store.api().obj("POST", "/api/logs/explain", body("text" to question)) }
                "${o.optString("answer")}\n\nWritten by ${o.optString("model")}. It can be wrong, so check before you change anything." to true
            } catch (e: ApiError) {
                e.message.orEmpty() to false
            }
        }
    }
    Column(Modifier.fillMaxSize()) {
        Header("Logs", m::back) { Secondary(if (paused) "Resume" else "Pause") { paused = !paused } }
        Column(Modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Segments(listOf("Traefik", "Requests"), view) { view = it; open = "" }
            Field("", query, { query = it }, hint = "Search the log")
            if (requests) Choice("Status", listOf("" to "Any status", "error" to "Errors (4xx, 5xx)", "server" to "Server errors (5xx)"), status) { status = it }
            else Choice("Level", listOf("debug" to "Every level", "info" to "Info and above", "warn" to "Warnings and errors", "error" to "Errors only"), level) { level = it }
            Waiting(r)
        }
        val o = r.obj ?: return@Column
        when {
            o.optString("state") == "off" && !requests -> Text(o.optString("error"), Modifier.padding(16.dp), color = Soft)
            o.optString("state") == "off" -> Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text("Requests are not being logged.", color = Soft)
                Secondary("Turn on") { m.open(Screen.Setup(true)) }
            }
            o.optString("state") == "broken" -> Column(Modifier.padding(16.dp)) { Problem(o.optString("error")) }
            else -> {
                val rows = o.optJSONArray(if (requests) "requests" else "lines")?.objects().orEmpty()
                LazyColumn(Modifier.fillMaxSize().padding(horizontal = 16.dp)) {
                    if (o.optBoolean("quiet")) item { Text("Traefik only logs errors now. To see more, set the log level to INFO in Traefik's main config file and restart it.", color = Soft, fontSize = 13.sp) }
                    items(rows.size) { i ->
                        val x = rows[i]
                        val key = x.toString()
                        val toggle = { open = if (open == key) "" else key }
                        val question = x.optString("ask")
                        if (requests) RequestLine(x, open == key, toggle)
                        else TraefikLine(x, open == key, toggle, o.optString("assist"), answers[question], { ask(question) })
                    }
                    if (rows.isEmpty()) item { Text("Nothing to show.", Modifier.padding(vertical = 16.dp), color = Soft) }
                    if (o.optBoolean("more")) item { Text("Only the newest ${rows.size} are shown. Search to find older ones.", Modifier.padding(vertical = 12.dp), color = Soft, fontSize = 13.sp) }
                }
            }
        }
    }
}

@Composable
private fun TraefikLine(x: JSONObject, open: Boolean, toggle: () -> Unit, who: String, answer: Pair<String, Boolean>?, ask: () -> Unit) {
    val text = x.optString("text")
    val level = when (x.optString("level")) {
        "error" -> "bad"
        "warn" -> "warn"
        else -> ""
    }
    Entry(text.substringBefore('\n').ifEmpty { text.trim().substringBefore('\n') }, x.optString("error"), level = level, onClick = toggle) {
        Text("${clock(x.optString("time"))} · ${x.optString("level")}", color = Soft, fontSize = 12.sp)
        if (open) {
            val fields = x.optJSONArray("fields")?.objects().orEmpty().joinToString("\n") { "${it.optString("name")}: ${it.optString("value")}" }
            Code(listOf(text.substringAfter('\n', ""), fields).filter { it.isNotEmpty() }.joinToString("\n").ifEmpty { text })
            val question = x.optString("ask")
            if (who.isNotEmpty() && question.isNotEmpty()) {
                if (answer != null) Text(answer.first, color = if (answer.second) Ink else Bad, fontSize = 14.sp)
                if (answer == null || !answer.second) Secondary(if (answer == null) "Ask Assist" else "Try again", onClick = ask)
                Text("What gets sent to $who", color = Soft, fontSize = 12.sp)
                Code(question)
            }
        }
    }
}

@Composable
private fun RequestLine(x: JSONObject, open: Boolean, toggle: () -> Unit) {
    val status = x.optInt("status")
    val level = if (status >= 500) "bad" else if (status >= 400) "warn" else ""
    val ms = x.optDouble("ms", 0.0)
    val took = if (ms < 1) "<1 ms" else if (ms < 1000) "${ms.toInt()} ms" else String.format(java.util.Locale.US, "%.1f s", ms / 1000)
    Entry("$status ${x.optString("method")} ${x.optString("domain")}${x.optString("path")}", "${x.optString("address")} · ${appName(x.optString("agent"))} · $took", level = level, onClick = toggle) {
        Text(clock(x.optString("time")), color = Soft, fontSize = 12.sp)
        if (open) Code("Route: ${x.optString("route").ifEmpty { "No route matched" }}\nSent as: ${x.optString("agent")}")
    }
}
