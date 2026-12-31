package io.github.aaronburt.traefikmanager

import android.app.Application
import android.os.Build
import androidx.compose.runtime.*
import kotlinx.coroutines.*
import org.json.JSONObject

sealed interface Screen {
    data class Route(val proto: String, val name: String) : Screen {
        var domain by mutableStateOf("")
    }
    class Edit(val original: Item?, initial: RouteForm) : Screen {
        var form by mutableStateOf(initial)
        var newName by mutableStateOf("")
        var sure by mutableStateOf(false)
    }

    class Yaml(val kind: String, val name: String, initial: String, val readOnly: String) : Screen {
        var text by mutableStateOf(initial)
    }

    data class Section(val id: String) : Screen

    class ServiceEdit(initial: ServiceForm, val item: Item?) : Screen {
        var form by mutableStateOf(initial)
        var name by mutableStateOf("")
    }

    class MiddlewareEdit(initial: MiddlewareForm, val item: Item?) : Screen {
        var form by mutableStateOf(initial)
        var name by mutableStateOf("")
    }

    class Upload(val id: String, val domains: String) : Screen {
        var cert by mutableStateOf<Pair<String, ByteArray>?>(null)
        var key by mutableStateOf<Pair<String, ByteArray>?>(null)
    }

    class Tls(initial: TlsForm) : Screen {
        var form by mutableStateOf(initial)
        var name by mutableStateOf("")
    }

    class Policy(initial: PolicyForm) : Screen {
        var form by mutableStateOf(initial)
    }

    data class Plugin(val id: String) : Screen
    data class Setup(val visits: Boolean) : Screen

    data object Review : Screen
}

class App : Application() {
    val model by lazy { Model(this) }
}

class Model(val app: Application) {
    val store = Store(app)
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    var left = 0L
    private var job: Job? = null
    private var close: (() -> Unit)? = null

    var signedIn by mutableStateOf(store.signedIn)
    var locked by mutableStateOf(store.signedIn && store.lock)
    var panel by mutableStateOf<Panel?>(null)
    var connected by mutableStateOf(true)
    var busy by mutableStateOf(false)
    var error by mutableStateOf("")

    var server by mutableStateOf(store.server)
    var email by mutableStateOf("")
    var password by mutableStateOf("")
    var code by mutableStateOf("")
    var half by mutableStateOf("")
    var pairing by mutableStateOf<Pair<String, String>?>(null)

    var tab by mutableStateOf(0)
    val stack = mutableStateListOf<Screen>()
    var period by mutableStateOf(1)
    var visitPeriod by mutableStateOf(1)
    var query by mutableStateOf("")
    var visits by mutableStateOf<JSONObject?>(null)
    var visitsError by mutableStateOf("")
    var lockOn by mutableStateOf(store.lock)
    var zoom by mutableStateOf(store.zoom)
    var contrast by mutableStateOf(store.contrast)
    var watchOn by mutableStateOf(store.watch)
    var watchMinutes by mutableStateOf(store.watchMinutes)
    var ticks by mutableStateOf(0)
    var notice by mutableStateOf("")
    var setup by mutableStateOf<JSONObject?>(null)
    var setupLink by mutableStateOf("")
    var guard: (String, () -> Unit) -> Unit = { _, work -> work() }
    var notifyOn by mutableStateOf(store.notify)

    private var raw: JSONObject? = null

    private val deviceName: String get() = "${Build.MANUFACTURER} ${Build.MODEL}".trim()

    fun open(screen: Screen) {
        error = ""
        notice = ""
        if (screen is Screen.Route) {
            visits = null
            visitsError = ""
        }
        stack.add(screen)
    }

    fun back() {
        error = ""
        notice = ""
        stack.removeLastOrNull()
    }

    fun watchEvery(minutes: Int) {
        watchMinutes = minutes
        store.watchMinutes = minutes
        Notices.schedule(app)
    }

    fun watching(on: Boolean) {
        watchOn = on
        store.watch = on
        store.missed = false
        Notices.schedule(app)
    }

    fun resize(percent: Int) {
        zoom = percent
        store.zoom = percent
    }

    fun contrasting(on: Boolean) {
        contrast = on
        store.contrast = on
        contrasted(on)
    }

    fun guarded(title: String, work: () -> Unit) = guard(title, work)

    fun lost() {
        if (signedIn) forget("You were signed out. Sign in again.")
    }

    private fun run(work: suspend () -> Unit) {
        if (busy) return
        busy = true
        error = ""
        notice = ""
        scope.launch {
            try {
                work()
            } catch (e: ApiError) {
                if (e.status == 401 && signedIn) forget("You were signed out. Sign in again.")
                else error = (listOf(e.message.orEmpty()) + e.problems).distinct().joinToString("\n")
            } finally {
                busy = false
            }
        }
    }

    private suspend fun <T> io(block: () -> T): T = withContext(Dispatchers.IO) { block() }

    fun connect() = run {
        val address = normaliseServer(server)
        val api = Api(address)
        if (half.isEmpty()) {
            val h = io { api.passwordStep(email.trim(), password) }
            half = h
            code = ""
        } else {
            val token = io { api.codeStep(half, code.trim(), deviceName) }
            signedInWith(address, token)
        }
    }

    fun startAgain() {
        half = ""
        code = ""
        error = ""
    }

    fun claim(address: String, pairCode: String) = run {
        val token = io { Api(address).claim(pairCode, deviceName) }
        pairing = null
        signedInWith(address, token)
    }

    private fun signedInWith(address: String, token: String) {
        store.server = address
        store.token = token
        server = address
        password = ""
        code = ""
        half = ""
        tab = 0
        stack.clear()
        signedIn = true
        start()
    }

    private fun forget(why: String) {
        stop()
        unregisterPush(app)
        store.clear()
        Notices.schedule(app)
        watchOn = false
        watchMinutes = 60
        zoom = 100
        contrast = false
        contrasted(false)
        StatusWidget.draw(app, null)
        signedIn = false
        locked = false
        panel = null
        raw = null
        stack.clear()
        notifyOn = false
        lockOn = true
        error = why
    }

    fun signOut() {
        val api = store.api()
        forget("")
        scope.launch(Dispatchers.IO) { runCatching { api.request("POST", "/api/sign-out") } }
    }

    fun start() {
        if (!signedIn || job?.isActive == true) return
        val api = store.api()
        job = scope.launch(Dispatchers.IO) {
            while (isActive) {
                try {
                    api.stream({ close = it }) { m -> scope.launch { if (job?.isActive == true) hear(m) } }
                } catch (e: ApiError) {
                    if (e.status == 401) {
                        withContext(Dispatchers.Main) { forget("You were signed out. Sign in again.") }
                        return@launch
                    }
                } catch (e: Exception) {
                }
                if (!isActive) break
                withContext(Dispatchers.Main) { connected = false }
                delay(3000)
            }
        }
    }

    fun stop() {
        job?.cancel()
        job = null
        close?.let { c -> scope.launch(Dispatchers.IO) { runCatching { c() } } }
        close = null
    }

    private fun hear(m: JSONObject) {
        if (m.optBoolean("gone")) return forget("You were signed out. Sign in again.")
        if (m.has("error")) {
            error = m.getString("error")
            return
        }
        val full = m.optJSONObject("state")
        val next = when {
            full != null -> full
            m.has("set") || m.has("items") -> merge(raw ?: return, m)
            else -> return
        }
        raw = next
        panel = Panel(next).also { StatusWidget.draw(app, it) }
        connected = true
    }

    fun loadVisits(route: String, domain: String = "") {
        val p = listOf("1h", "24h", "7d")[visitPeriod]
        val api = store.api()
        scope.launch {
            try {
                visitsError = ""
                visits = io { api.obj("GET", "/api/visits?period=$p&route=${enc(route)}&domain=${enc(domain)}") }
            } catch (e: ApiError) {
                visitsError = e.message.orEmpty()
            }
        }
    }

    fun act(method: String, path: String, body: JSONObject? = null, done: String = "", then: (Any?) -> Unit = {}) = run {
        val api = store.api()
        val result = io { api.request(method, path, body) }
        ticks++
        notice = done
        then(result)
    }

    fun openService(item: Item) = open(Screen.ServiceEdit(ServiceForm.of(item), item))

    fun openMiddleware(item: Item) = open(Screen.MiddlewareEdit(MiddlewareForm.of(item), item))

    private fun refused(why: String): Boolean {
        if (why.isNotEmpty()) error = why
        return why.isNotEmpty()
    }

    private fun path(kind: String, name: String) = "/api/config/$kind/${enc(name)}"

    private fun save(method: String, kind: String, name: String, body: JSONObject?) = run {
        val api = store.api()
        io { api.request(method, path(kind, name), body) }
        back()
        if (method == "DELETE") while (stack.isNotEmpty()) back()
        open(Screen.Review)
    }

    fun saveRoute(s: Screen.Edit) {
        val f = s.form
        val name = if (f.isNew) s.newName.trim() else f.name
        save(if (f.isNew) "POST" else "PUT", "${f.proto}/routers", name, f.body())
    }

    fun deleteRoute(s: Screen.Edit) {
        if (!s.sure) {
            s.sure = true
            return
        }
        save("DELETE", "${s.form.proto}/routers", s.form.name, null)
    }

    fun saveYaml(s: Screen.Yaml) = save("PUT", s.kind, s.name, JSONObject().put("yaml", s.text))

    fun delete(kind: String, name: String) = save("DELETE", kind, name, null)

    fun saveService(s: Screen.ServiceEdit) {
        val f = s.form
        if (refused(f.problem())) return
        val name = if (f.isNew) s.name.trim() else f.name
        save(if (f.isNew) "POST" else "PUT", "${f.proto}/services", name, f.body())
    }

    private suspend fun stored(f: MiddlewareForm, name: String): MiddlewareForm {
        if (f.typed?.name != "errors" || f.html == null || f.html == f.kept) return f
        val api = store.api()
        val body = JSONObject().put("name", name).put("html", f.html).put("service", f.service)
        val o = io { api.obj("POST", "/api/error-pages", body) }
        return f.copy(service = o.getString("service"), query = o.getString("query"), kept = f.html)
    }

    fun loadPage(s: Screen.MiddlewareEdit) {
        val f = s.form
        if (f.typed?.name != "errors" || f.html != null) return
        if (f.page.isEmpty()) {
            s.form = f.copy(html = PAGE_HTML, values = f.values + ("status" to f.values["status"].orEmpty().ifEmpty { "500-599" }))
            return
        }
        val api = store.api()
        scope.launch {
            try {
                val html = io { api.obj("GET", "/api/error-pages/${enc(f.page)}") }.getString("html")
                s.form = s.form.copy(html = html, kept = html)
            } catch (e: ApiError) {
                error = e.message.orEmpty()
                s.form = s.form.copy(html = PAGE_HTML)
            }
        }
    }

    private suspend fun hashed(f: MiddlewareForm): MiddlewareForm {
        if (f.typed?.name != "basicAuth") return f
        val api = store.api()
        val scrambled = Regex("^(\\$(2[abxy]?|apr1)\\$|\\{SHA\\})")
        val users = lines(f.values["users"].orEmpty()).map { line ->
            val user = line.substringBefore(':')
            val password = line.substringAfter(':')
            if (scrambled.containsMatchIn(password)) line
            else user + ":" + io { api.obj("POST", "/api/hash", JSONObject().put("password", password)) }.getString("hash")
        }
        return f.copy(values = f.values + ("users" to users.joinToString("\n")))
    }

    fun saveMiddleware(s: Screen.MiddlewareEdit) {
        if (refused(s.form.problem())) return
        run {
            val name = if (s.form.isNew) s.name.trim() else s.form.name
            val f = stored(hashed(s.form), name)
            s.form = f
            val api = store.api()
            io { api.request(if (f.isNew) "POST" else "PUT", path("${f.proto}/middlewares", name), f.body()) }
            back()
            open(Screen.Review)
        }
    }

    fun asCode(s: Screen.MiddlewareEdit) = run {
        val name = if (s.form.isNew) s.name.trim() else s.form.name
        val f = stored(hashed(s.form), name)
        s.form = f.copy(type = "yaml", yaml = f.code())
    }

    fun saveTls(s: Screen.Tls) {
        val f = s.form
        val name = if (f.isNew) s.name.trim() else f.name
        save(if (f.isNew || f.unset) "POST" else "PUT", "tls/options", name, f.body())
    }

    fun upload(s: Screen.Upload) = run {
        val api = store.api()
        val cert = s.cert ?: return@run
        val key = s.key ?: return@run
        io { api.upload("/api/certificates", if (s.id.isEmpty()) emptyMap() else mapOf("replace" to s.id), mapOf("certificate" to cert, "key" to key)) }
        back()
        open(Screen.Review)
    }

    fun passkeyOptions(then: (String, String) -> Unit) = run {
        val address = normaliseServer(server)
        val o = io { Api(address).obj("POST", "/api/sign-in/passkey/start") }
        then(o.getString("token"), o.getJSONObject("options").toString())
    }

    fun passkeySignIn(half: String, answer: String) = run {
        val address = normaliseServer(server)
        val body = JSONObject().put("token", half).put("credential", JSONObject(answer)).put("device", deviceName)
        val token = io { Api(address).obj("POST", "/api/sign-in/passkey", body) }.optString("token")
        if (token.isEmpty()) throw ApiError(0, "Update Traefik Manager on your server to use passkeys in the app.")
        signedInWith(address, token)
    }

    fun startSetup() = run {
        val address = normaliseServer(setupLink.substringBefore("#"))
        val t = setupLink.substringAfter("#setup-", "").trim()
        if (address.isEmpty() || t.isEmpty()) throw ApiError(0, "Paste the whole setup link.")
        val o = io { Api(address).obj("POST", "/api/setup/start", JSONObject().put("token", t)) }
        server = address
        setup = o.put("token", t)
    }

    fun finishSetup(name: String, address: String, password: String, code: String) = run {
        val o = setup ?: return@run
        val body = JSONObject().put("token", o.getString("token")).put("name", name).put("email", address)
            .put("password", password).put("code", code.trim()).put("device", deviceName)
        val at = server
        val token = io { Api(at).obj("POST", "/api/setup/finish", body) }.optString("token")
        if (token.isEmpty()) throw ApiError(0, "Your account is ready. Update Traefik Manager on your server to use the app.")
        setup = null
        setupLink = ""
        signedInWith(at, token)
    }

    fun discard(change: JSONObject) = run {
        val api = store.api()
        io { api.request("DELETE", "/api/changes/${change.getString("kind")}/${enc(change.getString("name"))}") }
    }

    fun apply() = run {
        val api = store.api()
        val result = io { api.obj("POST", "/api/apply") }
        val problems = result.optJSONArray("problems")?.objects().orEmpty().map { it.optString("message") }
        if (problems.isNotEmpty()) error = problems.joinToString("\n")
        else if (!result.optBoolean("landed", true)) error = "The files were written, but Traefik has not shown the change yet."
    }

    fun settle(id: String, keep: Boolean) = run {
        val api = store.api()
        io { api.request("POST", "/api/applied/${enc(id)}/${if (keep) "confirm" else "undo"}") }
    }

    fun openAlert(key: String) {
        val parts = key.split('|')
        if (key == ONLINE) return
        tab = 2
        stack.clear()
        if (parts.size == 3 && parts[0] == "route") open(Screen.Route(parts[1], bare(parts[2])))
    }

    fun openNote(note: JSONObject) {
        val kind = note.optString("kind")
        val proto = kind.substringBefore('/')
        val name = note.optString("name")
        val p = panel ?: return
        when (kind.substringAfter('/', "")) {
            "routers" -> open(Screen.Route(proto, name))
            "services" -> p.find("services", proto, name)?.let(::openService)
            "middlewares" -> p.find("middlewares", proto, name)?.let(::openMiddleware)
            "certificates", "options" -> open(Screen.Section("certificates"))
        }
    }
}
