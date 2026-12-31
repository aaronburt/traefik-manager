package io.github.aaronburt.traefikmanager

import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.sp
import org.json.JSONObject

private val PROVIDERS = listOf("anthropic" to "Anthropic", "gemini" to "Google Gemini", "openai" to "OpenAI or compatible")
private val MODELS = mapOf("anthropic" to "claude-opus-5-6", "gemini" to "gemini-helium", "openai" to "")

@Composable
fun AssistScreen(m: Model) {
    val r = remote(m, "/api/settings/assist")
    Page("Assist", m) {
        Text("Explains warnings and errors in Traefik's log, and what to do about them.", color = Soft)
        Waiting(r)
        val was = r.obj ?: return@Page
        AssistForm(m, was)
    }
}

@Composable
fun AssistForm(m: Model, was: JSONObject) {
    val saved = was.optString("provider").ifEmpty { "anthropic" }
    var on by remember(was.toString()) { mutableStateOf(was.optBoolean("on")) }
    var provider by remember(was.toString()) { mutableStateOf(saved) }
    var address by remember(was.toString()) { mutableStateOf(was.optString("address")) }
    var model by remember(was.toString()) { mutableStateOf(was.optString("model").ifEmpty { MODELS[saved].orEmpty() }) }
    var key by remember(was.toString()) { mutableStateOf("") }
    Check("Turn on", on) { on = it }
    Choice("Provider", PROVIDERS, provider) {
        val same = it == saved
        provider = it
        model = if (same) was.optString("model").ifEmpty { MODELS[it].orEmpty() } else MODELS[it].orEmpty()
        address = if (same) was.optString("address") else ""
        key = ""
    }
    if (provider == "openai") Field("Address", address, { address = it }, mono = true, keyboard = KeyboardType.Uri, hint = "https://api.openai.com/v1")
    val kept = was.optBoolean("hasKey") && provider == saved && address == was.optString("address")
    Field(if (provider == "openai") "API key (if it needs one)" else "API key", key, { key = it }, password = true, hint = if (kept) "Saved. Type to replace it." else "")
    Field("Model", model, { model = it }, mono = true)
    Text("An entry is only sent when you press Ask Assist on it. Domains, IP addresses, emails and anything that looks like a secret are masked first.", color = Soft, fontSize = 13.sp)
    Primary("Save", Modifier.fillMaxWidth(), !m.busy) {
        val sent = body("on" to on, "provider" to provider, "address" to if (provider == "openai") address else "", "model" to model, "key" to key)
        m.act("PUT", "/api/settings/assist", sent, if (on) "Assist is on. Open a warning in the log to use it." else "Assist is off.") { key = "" }
    }
    if (was.optString("model").isNotEmpty()) Sure("Remove key and settings", Modifier.fillMaxWidth(), !m.busy) { m.act("DELETE", "/api/settings/assist", done = "Assist removed.") }
}
