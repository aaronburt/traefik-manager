package io.github.aaronburt.traefikmanager

import android.content.Context
import android.content.pm.PackageManager
import android.graphics.BitmapFactory
import android.util.Base64
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject
import java.security.MessageDigest

private val ROLES = listOf("viewer" to "Viewer: can only look", "admin" to "Admin: can do everything")

fun body(vararg pairs: Pair<String, Any?>): JSONObject = JSONObject().also { o -> pairs.forEach { o.put(it.first, it.second) } }

fun appCert(context: Context): String {
    val info = context.packageManager.getPackageInfo(context.packageName, PackageManager.GET_SIGNING_CERTIFICATES)
    val cert = info.signingInfo?.apkContentsSigners?.firstOrNull() ?: return ""
    return MessageDigest.getInstance("SHA-256").digest(cert.toByteArray()).joinToString(":") { "%02X".format(it) }
}

@Composable
fun Qr(data: String, description: String) {
    val image = remember(data) {
        runCatching {
            val bytes = Base64.decode(data.substringAfter(','), Base64.DEFAULT)
            BitmapFactory.decodeByteArray(bytes, 0, bytes.size).asImageBitmap()
        }.getOrNull()
    }
    if (image != null) Image(image, description, Modifier.size(240.dp).background(Color.White).padding(8.dp))
}

@Composable
fun SessionsScreen(m: Model) {
    val r = remote(m, "/api/sessions")
    var phones by remember { mutableStateOf(false) }
    var current by remember { mutableStateOf("") }
    var next by remember { mutableStateOf("") }
    var code by remember { mutableStateOf("") }
    Page("Sessions", m) {
        Waiting(r)
        val o = r.obj ?: return@Page
        val list = o.optJSONArray("sessions")?.objects().orEmpty()
        Heading("Signed in browsers")
        list.forEach { s ->
            Entry(appName(s.optString("agent")), s.optString("address").ifEmpty { "Address not recorded" }) {
                Text("Signed in ${ago(s.optString("created"))}, last used ${ago(s.optString("seen"))}", color = Soft, fontSize = 13.sp)
                Sure("Sign out", enabled = !m.busy) { m.act("DELETE", "/api/sessions/${enc(s.optString("id"))}", done = "Signed out.") }
            }
        }
        if (list.isEmpty()) Text("No browsers are signed in.", color = Soft)
        val others = o.optInt("phones") - 1
        if (others > 0) Check("Remove my other ${count(others, "phone")} too", phones) { phones = it }
        Sure("Sign out every browser", Modifier.fillMaxWidth(), !m.busy) { m.act("POST", "/api/sessions/end", body("here" to false, "phones" to phones), "Signed out.") }
        if (o.optBoolean("password")) {
            Heading("Change password")
            Field("Current password", current, { current = it }, password = true)
            Field("New password, at least 12 characters", next, { next = it }, password = true)
            CodeField(code) { code = it }
            Text("Signs out your browsers. This phone stays signed in.", color = Soft, fontSize = 13.sp)
            Primary("Change password", Modifier.fillMaxWidth(), !m.busy && current.isNotEmpty() && next.length >= 12 && code.isNotBlank()) {
                m.act("POST", "/api/password", body("current" to current, "password" to next, "code" to code.trim(), "phones" to phones), "Password changed.") {
                    current = ""
                    next = ""
                    code = ""
                }
            }
        }
    }
}

@Composable
fun PhonesScreen(m: Model) {
    val r = remote(m, "/api/devices", every = 5000)
    var code by remember { mutableStateOf("") }
    var pair by remember { mutableStateOf<JSONObject?>(null) }
    val context = LocalContext.current
    Page("Phones", m) {
        Waiting(r)
        r.list.forEach { d ->
            Entry(d.optString("name") + if (d.optBoolean("current")) " (this phone)" else "", d.optString("person"), ago(d.optString("seen"))) {
                if (!d.optBoolean("current")) Sure("Remove", enabled = !m.busy) { m.act("DELETE", "/api/devices/${enc(d.optString("id"))}", done = "Phone removed.") }
            }
        }
        Heading("Add another phone")
        val p = pair
        if (p == null) {
            CodeField(code) { code = it }
            Primary("Show a QR code", Modifier.fillMaxWidth(), !m.busy && code.isNotBlank()) {
                m.act("POST", "/api/devices/pair", body("code" to code.trim())) { pair = it as? JSONObject; code = "" }
            }
        } else {
            Text("Scan this with the app on the other phone. It works once, for 5 minutes.")
            Qr(p.optString("qr"), "QR code that signs in the app")
            Secondary("Copy the link instead") { copy(context, p.optString("link"), true) }
            Secondary("Done") { pair = null }
        }
    }
}

@Composable
fun PasskeysScreen(m: Model, create: (String, (String) -> Unit) -> Unit) {
    val r = remote(m, "/api/passkeys")
    var code by remember { mutableStateOf("") }
    val context = LocalContext.current
    Page("Passkeys", m) {
        Waiting(r)
        val o = r.obj ?: return@Page
        val list = o.optJSONArray("passkeys")?.objects().orEmpty()
        list.forEach { k ->
            Entry(k.optString("name"), "Added ${day(k.optString("created"))}", if (k.isNull("used")) "Never used" else "Used " + ago(k.optString("used"))) {
                Sure("Remove", enabled = !m.busy) { m.act("DELETE", "/api/passkeys/${enc(k.optString("id"))}", done = "Passkey removed.") }
            }
        }
        if (list.isEmpty()) Text("No passkeys yet.", color = Soft)
        when {
            !o.optBoolean("available") -> Text("Passkeys need the panel to be on https with a domain name.", color = Soft)
            !o.optBoolean("app") -> {
                Text("To use passkeys in this app, add this line to the manager's environment and restart it.", color = Soft)
                Code("ANDROID_APP_CERT=" + remember { appCert(context) }, "Copy the line")
            }
            else -> {
                CodeField(code) { code = it }
                Primary("Add a passkey", Modifier.fillMaxWidth(), !m.busy && code.isNotBlank()) {
                    m.act("POST", "/api/passkeys/start", body("code" to code.trim())) { started ->
                        val s = started as JSONObject
                        code = ""
                        create(s.getJSONObject("options").toString()) { answer ->
                            m.act("POST", "/api/passkeys", body("token" to s.getString("token"), "credential" to JSONObject(answer)), "Passkey added.")
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun PeopleScreen(m: Model) {
    val people = remote(m, "/api/people")
    val settings = remote(m, "/api/settings")
    var name by remember { mutableStateOf("") }
    var email by remember { mutableStateOf("") }
    var role by remember { mutableStateOf("viewer") }
    var link by remember { mutableStateOf("" to "") }
    Page("People and sign-in", m) {
        if (link.second.isNotEmpty()) {
            Text("Setup link for ${link.first}. Send it privately. It works once, for 3 days.")
            Code(link.second, "Copy link", true)
        }
        Waiting(people)
        people.list.forEach { p ->
            var open by remember(p.optString("id")) { mutableStateOf(false) }
            val id = p.optString("id")
            val signs = if (p.optBoolean("ready")) "Password and code" + if (p.optInt("passkeys") > 0) ", " + count(p.optInt("passkeys"), "passkey") else "" else "Not set up yet"
            Entry(p.optString("name"), p.optString("email"), if (p.optString("role") == "admin") "Admin" else "Viewer", onClick = { open = !open }) {
                Text("$signs · last active ${if (p.isNull("lastActive")) "never" else ago(p.optString("lastActive"))}", color = Soft, fontSize = 13.sp)
                if (open) {
                    Choice("Role", ROLES, p.optString("role")) { m.act("PATCH", "/api/people/${enc(id)}", body("role" to it), "Role changed.") }
                    Sure("New setup link", enabled = !m.busy, color = Ink) {
                        m.act("POST", "/api/people/${enc(id)}/reset") { link = p.optString("name") to (it as JSONObject).getString("setupLink") }
                    }
                    Sure("Remove ${p.optString("name")}", enabled = !m.busy) { m.act("DELETE", "/api/people/${enc(id)}", done = "Removed.") }
                }
            }
        }
        Heading("Add a person")
        Field("Name", name, { name = it })
        Field("Email", email, { email = it }, keyboard = KeyboardType.Email)
        Choice("Role", ROLES, role) { role = it }
        Primary("Add person", Modifier.fillMaxWidth(), !m.busy && name.isNotBlank() && email.isNotBlank()) {
            m.act("POST", "/api/people", body("name" to name, "email" to email, "role" to role)) {
                link = name.trim() to (it as JSONObject).getString("setupLink")
                name = ""
                email = ""
            }
        }
        Heading("Sign-in rules")
        Waiting(settings)
        val s = settings.obj ?: return@Page
        val rules = s.optJSONObject("signIn") ?: JSONObject()
        fun rule(key: String, value: Any) = m.act("PUT", "/api/settings/sign-in", body(key to value), "Sign-in rules saved.")
        val idle = s.optInt("idleMinutes")
        Pick("Sign browsers out after no activity for", listOf(15, 30, 240), idle, { if (it % 60 == 0) count(it / 60, "hour") else count(it, "minute") }) {
            m.act("PUT", "/api/settings/idle", body("minutes" to it), "Sign-in rules saved.")
        }
        Pick("Wrong tries before a wait", listOf(3, 5, 10), rules.optInt("tries"), Int::toString) { rule("tries", it) }
        Pick("Length of the wait", listOf(5, 15, 60), rules.optInt("waitMinutes"), { if (it == 60) "1 hour" else "$it minutes" }) { rule("waitMinutes", it) }
        Check("Give browsers that signed in before their own tries", rules.optBoolean("remember"), !m.busy) { rule("remember", it) }
        Check("After 50 wrong passwords for one person, make new browsers wait", rules.optBoolean("limitPerson"), !m.busy) { rule("limitPerson", it) }
        AddressNote(s.optJSONObject("address"))
    }
}

@Composable
fun Pick(label: String, values: List<Int>, current: Int, text: (Int) -> String, onPick: (Int) -> Unit) {
    Choice(label, (values + current).distinct().sorted().map { it.toString() to text(it) }, current.toString()) { onPick(it.toInt()) }
}

@Composable
private fun AddressNote(a: JSONObject?) {
    a ?: return
    val why = when (a.optString("problem")) {
        "untrusted" -> "The manager doesn't trust the proxy in front of it. Set TRUSTED_PROXIES to that proxy's network."
        "proxy" -> "Traefik doesn't trust the proxy in front of it. Add that proxy to forwardedHeaders.trustedIPs on the entry point."
        "docker" -> "This looks like Docker's own address."
        else -> ""
    }
    if (why.isEmpty()) Text("Your address here is ${a.optString("yours")}.", color = Soft, fontSize = 13.sp)
    else Text("Visitors may all look like ${a.optString("yours")}, so they share one limit. $why", color = Warn)
}

private val MISSED = mapOf("password" to "Wrong password", "code" to "Right password, wrong code", "passkey" to "Passkey refused", "pairing" to "Wrong phone code", "account" to "No account for this email", "blocked" to "Made to wait")

@Composable
fun FailedScreen(m: Model) {
    val r = remote(m, "/api/sign-ins", every = 10_000)
    val settings = remote(m, "/api/settings")
    Page("Failed sign-ins", m) {
        Waiting(r)
        r.list.forEach { x ->
            val who = if (x.optBoolean("several")) "Several names" else x.optString("name").ifEmpty { "No name" } + if (x.optString("name").isNotEmpty() && !x.optBoolean("known")) " (no such person)" else ""
            Entry(MISSED[x.optString("why")] ?: x.optString("why"), "${x.optString("address")} · $who", count(x.optInt("n"), "time"), if (x.optString("why") == "code") "warn" else "") {
                Text(ago(x.optString("last")), color = Soft, fontSize = 13.sp)
            }
        }
        if (r.data != null && r.list.isEmpty()) Text("No failed sign-ins.", color = Soft)
        if (r.list.isNotEmpty()) Sure("Clear the list", Modifier.fillMaxWidth(), !m.busy) { m.act("DELETE", "/api/sign-ins") }
        val s = settings.obj ?: return@Page
        AddressNote(s.optJSONObject("address")?.takeIf { it.optString("problem").isNotEmpty() })
        val rules = s.optJSONObject("signIn") ?: JSONObject()
        Pick("Keep the list for", listOf(0, 7, 30, 90), rules.optInt("keepDays"), { if (it == 0) "Off" else "$it days" }) { m.act("PUT", "/api/settings/sign-in", body("keepDays" to it), "Saved.") }
        Pick("Send an alert after", listOf(0, 10, 20, 50), rules.optInt("alertAfter"), { if (it == 0) "Never" else "$it in 15 minutes" }) { m.act("PUT", "/api/settings/sign-in", body("alertAfter" to it), "Saved.") }
    }
}

private val FORMATS = listOf("discord" to "Discord", "ntfy" to "ntfy", "json" to "Other (JSON)")

@Composable
fun WebhooksScreen(m: Model) {
    val r = remote(m, "/api/webhooks")
    var format by remember { mutableStateOf("discord") }
    var url by remember { mutableStateOf("") }
    var token by remember { mutableStateOf("") }
    var name by remember { mutableStateOf("") }
    Page("Alerts", m) {
        Text("Sent when a certificate is about to expire or fails to renew, a route or server goes down, or Traefik can't be reached, and again when it's fixed.", color = Soft)
        Waiting(r)
        r.list.forEach { h ->
            val id = h.optString("id")
            val failed = h.optString("error")
            val sent = when {
                h.isNull("sent") -> "Nothing sent since the last restart"
                failed.isNotEmpty() -> "Failed ${ago(h.optString("sent"))}: $failed"
                else -> "Sent ${ago(h.optString("sent"))}"
            }
            Entry(h.optString("name"), h.optString("address"), FORMATS.firstOrNull { it.first == h.optString("format") }?.second.orEmpty()) {
                Text(sent, color = if (failed.isNotEmpty()) Warn else Soft, fontSize = 13.sp)
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Secondary("Send test", enabled = !m.busy) { m.act("POST", "/api/webhooks/${enc(id)}/test", done = "Test sent.") }
                    Sure("Remove", enabled = !m.busy) { m.act("DELETE", "/api/webhooks/${enc(id)}", done = "Webhook removed.") }
                }
            }
        }
        Heading("Add a webhook")
        Choice("Type", FORMATS, format) { format = it }
        Field(if (format == "ntfy") "Topic address" else "Webhook URL", url, { url = it }, mono = true, keyboard = KeyboardType.Uri)
        if (format != "discord") Field("Access token (optional)", token, { token = it }, password = true)
        Field("Name (optional)", name, { name = it })
        Primary("Add webhook", Modifier.fillMaxWidth(), !m.busy && url.isNotBlank()) {
            m.act("POST", "/api/webhooks", body("name" to name, "format" to format, "url" to url, "token" to if (format == "discord") "" else token), "Webhook added. Send a test to check it.") {
                url = ""
                token = ""
                name = ""
            }
        }
    }
}

@Composable
fun PluginsScreen(m: Model) {
    val r = remote(m, "/api/plugins")
    Page("Plugins", m) {
        Waiting(r)
        r.list.forEach { p ->
            val state = if (!p.optBoolean("reachable")) "Not reachable" else if (p.optBoolean("on")) "On" else "Off"
            Entry(p.optString("name"), "${p.optString("version")} · $state", level = if (p.optBoolean("reachable")) "" else "warn", onClick = { m.open(Screen.Plugin(p.optString("id"))) })
        }
        if (r.data != null && r.list.isEmpty()) Text("No plugins yet.", color = Soft)
        Text("Add plugins in your compose file.", color = Soft)
    }
}

@Composable
fun PluginScreen(m: Model, id: String) {
    val r = remote(m, "/api/plugins/${enc(id)}")
    val values = remember { mutableStateMapOf<String, String>() }
    var on by remember { mutableStateOf<Boolean?>(null) }
    val o = r.obj
    val plugin = o?.optJSONObject("plugin")
    val fields = o?.optJSONArray("fields")?.objects().orEmpty()
    val checked = on ?: plugin?.optBoolean("on") ?: false
    Page(plugin?.optString("name") ?: id, m) {
        Waiting(r)
        if (o == null || plugin == null) return@Page
        if (!plugin.optBoolean("reachable")) Text("The plugin is not reachable, so it can only be turned off.", color = Warn)
        Check("Turn on", checked) { on = it }
        fields.forEach { f ->
            val key = f.optString("key")
            val secret = f.optString("kind") == "secret"
            Field(f.optString("label") + if (secret && f.optBoolean("saved")) " (leave empty to keep the saved one)" else "", values[key] ?: f.optString("value"), { values[key] = it }, password = secret)
        }
        if (plugin.optBoolean("reachable")) {
            Text("Redirect address to give your provider", color = Soft)
            Code(o.optString("callback"), "Copy address")
        }
        Primary("Save plugin", Modifier.fillMaxWidth(), !m.busy) {
            val settings = JSONObject()
            fields.forEach { settings.put(it.optString("key"), values[it.optString("key")] ?: it.optString("value")) }
            m.act("PUT", "/api/plugins/${enc(id)}", body("on" to checked, "settings" to settings), "Plugin saved.")
        }
    }
}

@Composable
fun UpdatesScreen(m: Model, panel: Panel) {
    Page("Updates", m) {
        if (!panel.json.optBoolean("canUpdate")) {
            Text("Updates are not turned on. The README explains how.", color = Soft)
            return@Page
        }
        val r = remote(m, "/api/updates", every = 2000)
        Waiting(r)
        val o = r.obj ?: return@Page
        val busy = o.optString("busy")
        o.optJSONArray("items")?.objects()?.forEach { it ->
            val id = it.optString("id")
            val name = when (id) {
                "traefik" -> "Traefik"
                "restarter" -> "Restarter"
                else -> "Traefik Manager"
            }
            val latest = it.optString("latest")
            val state = if (busy == "updating" && o.optString("which") == id) "Updating" else when (it.optString("state")) {
                "available" -> if (latest.isNotEmpty() && latest != it.optString("version")) "$latest is available" else "A newer image is available"
                "current" -> "Up to date"
                "updated" -> "Updated"
                "failed" -> "Failed"
                "pinned" -> "Pinned to one image"
                else -> ""
            }
            Entry(name, state, it.optString("version"), if (it.optString("state") == "failed") "bad" else "") {
                if (it.optString("error").isNotEmpty()) Text(it.optString("error"), color = Soft, fontSize = 13.sp)
                if (it.optString("state") == "available" && busy.isEmpty()) Sure("Update $name", color = Ink) { m.act("POST", "/api/updates/${enc(id)}") }
            }
        }
        Primary(if (busy == "checking") "Checking" else "Check for updates", Modifier.fillMaxWidth(), !m.busy && busy.isEmpty()) { m.act("POST", "/api/updates/check") }
        Text("Updating restarts it, so your sites or the panel stop answering for a moment.", color = Soft, fontSize = 13.sp)
    }
}

@Composable
fun RestartState(o: JSONObject?) {
    when (o?.optString("state")) {
        "restarting" -> Text("Restarting Traefik", fontWeight = FontWeight.Bold)
        "running" -> Text("Traefik is running again", color = Add, fontWeight = FontWeight.Bold)
        "failed" -> Problem("Traefik didn't come back. " + o.optString("error"))
    }
}

@Composable
fun RestartScreen(m: Model, panel: Panel) {
    Page("Restart Traefik", m) {
        if (!panel.json.optBoolean("canRestart")) {
            Text("Restarting is not set up. The README explains how.", color = Soft)
            return@Page
        }
        val r = remote(m, "/api/restart", every = 1500)
        RestartState(r.obj)
        Text("Your sites stop answering for a few seconds.")
        Sure("Restart Traefik", Modifier.fillMaxWidth(), !m.busy && r.obj?.optString("state") != "restarting") { m.guarded("Restart Traefik") { m.act("POST", "/api/restart") } }
    }
}

@Composable
fun SetupScreen(m: Model, visits: Boolean) {
    val path = if (visits) "/api/visits/setup" else "/api/counts/setup"
    val plan = remote(m, path)
    val restart = remote(m, "/api/restart", every = 2000)
    Page(if (visits) "Turn on visitor details" else "Turn on request counts", m) {
        if (visits) Text("Keeps each visitor's address, app and paths for 7 days. Only admins see it.")
        RestartState(restart.obj)
        Waiting(plan)
        val o = plan.obj ?: return@Page
        if (o.optString("before") == o.optString("after")) {
            Text("It is already on.", color = Soft)
            return@Page
        }
        Heading("Changes to Traefik's main config file")
        Diff(o.optString("before"), o.optString("after"))
        Text("Traefik restarts, so your sites stop answering for a few seconds.")
        Sure("Apply and restart Traefik", Modifier.fillMaxWidth(), !m.busy, Ink) { m.guarded("Change Traefik's config") { m.act("POST", path, body("sum" to o.optString("sum"))) } }
    }
}
