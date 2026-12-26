package io.github.aaronburt.traefikmanager

import android.app.Application
import android.os.Build
import androidx.compose.runtime.*
import kotlinx.coroutines.*
import org.json.JSONObject

sealed interface Screen {
    data class Route(val proto: String, val name: String) : Screen
    class Edit(val original: Item?, initial: RouteForm) : Screen {
        var form by mutableStateOf(initial)
        var newName by mutableStateOf("")
        var sure by mutableStateOf(false)
    }

    class Yaml(val kind: String, val name: String, initial: String, val readOnly: String) : Screen {
        var text by mutableStateOf(initial)
    }

    class Service(val proto: String, val name: String, initial: List<String>) : Screen {
        var servers by mutableStateOf(initial)
    }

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
    var notifyOn by mutableStateOf(store.notify)

    private var raw: JSONObject? = null

    private val deviceName: String get() = "${Build.MANUFACTURER} ${Build.MODEL}".trim()

    fun open(screen: Screen) {
        error = ""
        if (screen is Screen.Route) {
            visits = null
            visitsError = ""
        }
        stack.add(screen)
    }

    fun back() {
        error = ""
        stack.removeLastOrNull()
    }

    private fun run(work: suspend () -> Unit) {
        if (busy) return
        busy = true
        error = ""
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

    fun loadVisits(route: String) {
        val p = listOf("1h", "24h", "7d")[visitPeriod]
        val api = store.api()
        scope.launch {
            try {
                visitsError = ""
                visits = io { api.obj("GET", "/api/visits?period=$p&route=${enc(route)}") }
            } catch (e: ApiError) {
                visitsError = e.message.orEmpty()
            }
        }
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

    fun saveService(item: Item, servers: List<String>) = save("PUT", item.kind, item.name, serviceBody(item, servers))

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
            "services" -> p.find("services", proto, name)?.let { open(Screen.Service(proto, it.name, it.servers)) }
        }
    }
}
