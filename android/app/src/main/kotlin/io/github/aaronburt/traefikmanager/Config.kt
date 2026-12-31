package io.github.aaronburt.traefikmanager

import android.net.Uri
import android.provider.OpenableColumns
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

private val KINDS = listOf("http" to "Web (HTTP)", "tcp" to "Other (TCP)", "udp" to "Other (UDP)")

private fun protoTag(item: Item) = if (item.proto == "http") "" else " · ${item.proto.uppercase()}"
private fun pending(item: Item) = if (item.change.isNotEmpty()) "Pending" else ""
private fun usedBy(item: Item): String {
    val names = item.json.optJSONArray("usedBy")?.strings()?.map(::bare).orEmpty()
    return if (names.isEmpty()) "No routes" else "Used by " + names.joinToString()
}

@Composable
fun ServicesScreen(m: Model, panel: Panel) {
    Page("Services", m, action = { if (panel.isAdmin) Secondary("Add") { m.open(Screen.ServiceEdit(ServiceForm("", "http", true), null)) } }) {
        val list = panel.items("services").filter { it.json.optString("source") != "internal" }
        list.forEach { s ->
            val sick = s.level.takeIf { it == "bad" || it == "warn" }.orEmpty()
            val detail = if (sick.isNotEmpty()) s.statusText else s.servers.joinToString().ifEmpty { s.definition.keys().asSequence().firstOrNull().orEmpty() }
            Entry(s.name + protoTag(s), detail, pending(s), sick, { m.openService(s) }) { Text(usedBy(s), color = Soft, fontSize = 13.sp) }
        }
        if (list.isEmpty()) Text("No services yet.", color = Soft)
    }
}

@Composable
fun ServiceEditScreen(m: Model, panel: Panel, screen: Screen.ServiceEdit) {
    val f = screen.form
    val item = if (f.isNew) null else panel.find("services", f.proto, f.name)
    val editable = panel.isAdmin && item?.readOnly.isNullOrEmpty()
    fun set(next: ServiceForm) { screen.form = next }
    Page(
        if (f.isNew) "Add service" else f.name, m,
        bottom = if (!editable) null else ({
            Secondary("Cancel", Modifier.weight(1f), onClick = m::back)
            Primary("Save", Modifier.weight(2f), !m.busy && (!f.isNew || screen.name.isNotBlank())) { m.saveService(screen) }
        }),
    ) {
        if (!item?.readOnly.isNullOrEmpty()) Text(item!!.readOnly, color = Soft)
        item?.serverStatus?.filterValues { it != "UP" }?.keys?.forEach { Text("Down: $it", color = Warn, fontFamily = Mono) }
        if (!editable) {
            if (item != null) Code(item.yaml.ifEmpty { item.servers.joinToString("\n") })
            return@Page
        }
        if (f.isNew) {
            Field("Name", screen.name, { screen.name = it }, mono = true)
            Choice("Traffic type", KINDS, f.proto) { set(f.copy(proto = it)) }
        }
        if (f.yaml != null) {
            Field("Service settings (YAML)", f.yaml, { set(f.copy(yaml = it)) }, mono = true, lines = 10)
        } else {
            f.servers.forEachIndexed { i, s ->
                Field("Server ${i + 1}", s, { v -> set(f.copy(servers = f.servers.toMutableList().also { it[i] = v })) }, mono = true, keyboard = KeyboardType.Uri, hint = if (f.proto == "http") "http://10.0.0.5:8080" else "10.0.0.5:5432")
                if (f.servers.size > 1) TextButton({ set(f.copy(servers = f.servers.filterIndexed { j, _ -> j != i })) }) { Text("Remove this server") }
            }
            TextButton({ set(f.copy(servers = f.servers + "")) }) { Text("Add a server") }
            if (f.proto == "http") {
                Field("Health check path", f.check, { set(f.copy(check = it)) }, mono = true, hint = "/healthz")
                Choice("Share requests by", STRATEGIES, f.strategy) { set(f.copy(strategy = it)) }
                Check("Keep each visitor on the same server", f.sticky) { set(f.copy(sticky = it)) }
            }
            Field("Extra loadBalancer settings (YAML)", f.extra, { set(f.copy(extra = it)) }, mono = true, lines = 3)
            if (f.isNew) TextButton({ set(f.copy(yaml = yaml(f.body().getJSONObject("definition")).trimEnd())) }) { Text("Write it as YAML") }
        }
        if (!f.isNew) Sure("Delete service", Modifier.fillMaxWidth(), !m.busy) { m.delete("${f.proto}/services", f.name) }
    }
}

@Composable
fun MiddlewaresScreen(m: Model, panel: Panel) {
    Page("Middlewares", m, action = { if (panel.isAdmin) Secondary("Add") { m.open(Screen.MiddlewareEdit(MiddlewareForm("", "http", true), null)) } }) {
        val list = panel.items("middlewares").filter { it.json.optString("source") != "internal" }
        list.forEach { x ->
            Entry(x.name + protoTag(x), label(x), pending(x), onClick = { m.openMiddleware(x) }) { Text(usedBy(x), color = Soft, fontSize = 13.sp) }
        }
        if (list.isEmpty()) Text("No middlewares yet.", color = Soft)
    }
}

@Composable
fun MiddlewareEditScreen(m: Model, panel: Panel, screen: Screen.MiddlewareEdit) {
    val f = screen.form
    val item = if (f.isNew) null else panel.find("middlewares", f.proto, f.name)
    val long = item?.json?.optBoolean("long") == true
    val editable = panel.isAdmin && item?.readOnly.isNullOrEmpty() && !long
    fun set(next: MiddlewareForm) { screen.form = next }
    Page(
        if (f.isNew) "Add middleware" else f.name, m,
        bottom = if (!editable) null else ({
            Secondary("Cancel", Modifier.weight(1f), onClick = m::back)
            Primary("Save", Modifier.weight(2f), !m.busy && (!f.isNew || screen.name.isNotBlank())) { m.saveMiddleware(screen) }
        }),
    ) {
        if (!item?.readOnly.isNullOrEmpty()) Text(item!!.readOnly, color = Soft)
        if (long) Text("This list is too long to edit on the phone.", color = Soft)
        if (!editable) {
            item?.let { Text(label(it)) }
            if (panel.isAdmin && item != null) {
                val whole = remote(m, "/api/config/${item.kind}/${enc(item.name)}")
                Waiting(whole)
                whole.obj?.let { Code(it.optString("yaml").take(20_000)) }
            }
            return@Page
        }
        if (f.isNew) {
            Field("Name", screen.name, { screen.name = it }, mono = true)
            Choice("Traffic type", KINDS.take(2), f.proto) { set(MiddlewareForm("", it, true, if (it == "http") "headers" else "yaml")) }
            if (f.proto == "http" && f.type != "yaml") Choice("What it does", TYPES.map { it.name to it.label }, f.type) { set(MiddlewareForm("", f.proto, true, it)) }
        }
        val t = f.typed
        if (t == null) {
            Field("Middleware settings (YAML)", f.yaml, { set(f.copy(yaml = it)) }, mono = true, lines = 10)
        } else {
            t.settings.forEach { s ->
                val value = f.values[s.key].orEmpty()
                fun put(v: String) = set(f.copy(values = f.values + (s.key to v)))
                when (s.kind) {
                    "bool" -> Check(s.label, value == "true") { put(it.toString()) }
                    "list" -> Field(s.label, value, ::put, mono = true, lines = 3)
                    "codes" -> Field(s.label, value, ::put, mono = true)
                    else -> Field(s.label, value, ::put, mono = true, keyboard = KeyboardType.Number)
                }
            }
            if (t.name == "errors") {
                LaunchedEffect(f.type) { m.loadPage(screen) }
                val html = screen.form.html
                if (html == null) Text("Loading", color = Soft)
                else {
                    Field("Page HTML", html, { set(f.copy(html = it)) }, mono = true, lines = 12)
                    Text("{{status}} and {{message}} become the error's code and name.", color = Soft, fontSize = 13.sp)
                    Heading("Preview")
                    PagePreview(previewPage(html, f.values["status"].orEmpty()))
                }
            }
            if (t.name == "basicAuth") Text("New passwords are stored scrambled.", color = Soft, fontSize = 13.sp)
            if (t.settings.isEmpty()) Text("Nothing to set up.", color = Soft)
            Field("Extra ${t.name} settings (YAML)", f.extra, { set(f.copy(extra = it)) }, mono = true, lines = 3)
            TextButton({ m.asCode(screen) }, enabled = !f.isNew || t.name != "errors" || screen.name.isNotBlank()) { Text("Write it as YAML") }
        }
        if (!f.isNew) Sure("Delete middleware", Modifier.fillMaxWidth(), !m.busy) { m.delete("${f.proto}/middlewares", f.name) }
    }
}

fun tlsOptions(panel: Panel): List<Item> =
    panel.json.optJSONObject("draft")?.optJSONArray("tls/options")?.objects()?.map(::Item).orEmpty()

@Composable
fun CertificatesScreen(m: Model, panel: Panel) {
    Page("Certificates", m, action = { if (panel.isAdmin) Secondary("Upload") { m.open(Screen.Upload("", "")) } }) {
        val list = panel.json.optJSONArray("certificates")?.objects().orEmpty()
        list.forEach { c ->
            val domains = c.optJSONArray("domains")?.strings().orEmpty()
            val until = c.optString("notAfter")
            val days = runCatching { java.time.Duration.between(java.time.Instant.now(), java.time.Instant.parse(until)).toDays() }.getOrNull()
            val level = when {
                days != null && days < 0 -> "bad"
                c.optString("error").isNotEmpty() -> "warn"
                days != null && days < 14 -> "warn"
                else -> ""
            }
            val expiry = when {
                days == null -> "Not issued yet"
                days < 0 -> "Expired ${day(until)}"
                else -> "Expires ${day(until)}, in ${count(days.toInt(), "day")}"
            }
            val from = if (c.optString("source") == "file") "Uploaded certificate" else c.optString("issuer").ifEmpty { "Automatic, " + c.optString("source") }
            val replaceable = panel.isAdmin && c.optString("source") == "file" && c.optString("readOnly").isEmpty()
            Entry(domains.joinToString().ifEmpty { c.optString("id") }, expiry, if (replaceable) "Change" else "", level, if (replaceable) ({ m.open(Screen.Upload(c.optString("id"), domains.joinToString())) }) else null) {
                Text(from, color = Soft, fontSize = 13.sp)
                if (c.optString("error").isNotEmpty()) Text(c.optString("error"), color = Warn, fontSize = 13.sp)
            }
        }
        if (list.isEmpty()) Text("No certificates yet.", color = Soft)
        Row { Heading("TLS rules", Modifier.weight(1f).padding(top = 12.dp)); if (panel.isAdmin) Secondary("Add") { m.open(Screen.Tls(TlsForm("", true))) } }
        val rules = tlsOptions(panel)
        val all = if (rules.any { it.name == "default" }) rules else listOf(null) + rules
        all.forEach { o ->
            val form = if (o == null) TlsForm("default", false, unset = true) else TlsForm.of(o)
            val can = panel.isAdmin && o?.readOnly.isNullOrEmpty()
            Entry(form.name, "Oldest version ${tlsName(form.min)}" + if (form.sni) ", unknown domains refused" else "", onClick = if (can) ({ m.open(Screen.Tls(form)) }) else null)
        }
    }
}

@Composable
fun UploadScreen(m: Model, screen: Screen.Upload) {
    val context = LocalContext.current
    fun read(uri: Uri?): Pair<String, ByteArray>? {
        uri ?: return null
        val name = context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { if (it.moveToFirst()) it.getString(0) else null } ?: "file.pem"
        val data = context.contentResolver.openInputStream(uri)?.use { input ->
            val buffer = ByteArray(512 * 1024)
            var n = 0
            while (n < buffer.size) {
                val got = input.read(buffer, n, buffer.size - n)
                if (got < 0) break
                n += got
            }
            buffer.copyOf(n)
        } ?: return null
        return name to data
    }
    val cert = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { read(it)?.let { f -> screen.cert = f } }
    val key = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { read(it)?.let { f -> screen.key = f } }
    Page(
        if (screen.id.isEmpty()) "Upload certificate" else "Replace certificate", m,
        bottom = {
            Secondary("Cancel", Modifier.weight(1f), onClick = m::back)
            Primary("Save", Modifier.weight(2f), !m.busy && screen.cert != null && screen.key != null) { m.upload(screen) }
        },
    ) {
        if (screen.id.isNotEmpty()) Text("Now covers ${screen.domains}", color = Soft)
        Secondary(screen.cert?.first ?: "Choose the certificate file", Modifier.fillMaxWidth()) { cert.launch(arrayOf("*/*")) }
        Secondary(screen.key?.first ?: "Choose the private key file", Modifier.fillMaxWidth()) { key.launch(arrayOf("*/*")) }
        if (screen.id.isNotEmpty()) Sure("Delete certificate", Modifier.fillMaxWidth(), !m.busy) { m.delete("tls/certificates", screen.id) }
    }
}

@Composable
fun TlsScreen(m: Model, screen: Screen.Tls) {
    val f = screen.form
    fun set(next: TlsForm) { screen.form = next }
    Page(
        if (f.isNew) "Add TLS rules" else "${f.name} TLS rules", m,
        bottom = {
            Secondary("Cancel", Modifier.weight(1f), onClick = m::back)
            Primary("Save", Modifier.weight(2f), !m.busy && (!f.isNew || screen.name.isNotBlank())) { m.saveTls(screen) }
        },
    ) {
        if (f.isNew) Field("Name", screen.name, { screen.name = it }, mono = true)
        Choice("Oldest version allowed", listOf("VersionTLS12" to "TLS 1.2", "VersionTLS13" to "TLS 1.3"), f.min) { set(f.copy(min = it)) }
        Check("Refuse visitors asking for an unknown domain", f.sni) { set(f.copy(sni = it)) }
        Field("Extra TLS settings (YAML)", f.extra, { set(f.copy(extra = it)) }, mono = true, lines = 4)
        if (!f.isNew && !f.unset && f.name != "default") Sure("Delete TLS rules", Modifier.fillMaxWidth(), !m.busy) { m.delete("tls/options", f.name) }
    }
}
