package io.github.aaronburt.traefikmanager

import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test
import java.io.File
import java.nio.ByteBuffer
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec
import kotlin.concurrent.thread

class LiveTest {
    private val url: String? = System.getenv("TM_LIVE_URL")

    private fun totp(secret: String, step: Long): String {
        var buffer = 0
        var bits = 0
        val key = java.io.ByteArrayOutputStream()
        for (c in secret) {
            buffer = (buffer shl 5) or "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567".indexOf(c)
            bits += 5
            if (bits >= 8) {
                bits -= 8
                key.write(buffer shr bits)
            }
        }
        val mac = Mac.getInstance("HmacSHA1").apply { init(SecretKeySpec(key.toByteArray(), "HmacSHA1")) }
        val h = mac.doFinal(ByteBuffer.allocate(8).putLong(step).array())
        val n = ByteBuffer.wrap(h, h.last().toInt() and 15, 4).int and 0x7fffffff
        return String.format("%06d", n % 1_000_000)
    }

    @Test
    fun signInStreamEditApplyAndSignOut() {
        assumeTrue(url != null)
        val api = Api(url!!)
        val half = api.passwordStep("sam@example.com", "correct horse battery")
        val secret = File(System.getenv("TM_LIVE_SECRET")!!).readText().trim()
        Thread.sleep(30_000 - System.currentTimeMillis() % 30_000 + 200)
        api.token = api.codeStep(half, totp(secret, System.currentTimeMillis() / 30_000), "Test phone")

        var state: JSONObject? = null
        var patches = 0
        var close: () -> Unit = {}
        val reader = thread {
            runCatching {
                api.stream({ close = it }) { m ->
                    val full = m.optJSONObject("state")
                    if (full != null) state = full
                    else if (m.has("set") || m.has("items")) { state = merge(state!!, m); patches++ }
                }
            }
        }
        fun panel(): Panel = Panel(state!!)
        fun until(what: String, ok: (Panel) -> Boolean) {
            val end = System.currentTimeMillis() + 30_000
            while (System.currentTimeMillis() < end) {
                if (state != null && ok(panel())) return
                Thread.sleep(200)
            }
            fail("never saw $what")
        }
        until("the routes") { it.find("routers", "http", "shop") != null }

        val shop = panel().find("routers", "http", "shop")!!
        val form = RouteForm.of(shop)
        api.request("PUT", "/api/config/http/routers/shop", form.body())
        until("no change for an untouched form") { it.changes.isEmpty() }

        api.request("PUT", "/api/config/http/routers/shop", form.copy(middlewares = listOf("compress", "rate-limit")).body())
        until("the pending change") { it.changes.size == 1 }
        val change = panel().changes[0]
        assertTrue(diff(change.getString("beforeYaml"), change.getString("afterYaml")).any { it.mark == '+' && it.text.contains("rate-limit") })

        api.request("POST", "/api/config/http/routers/phone-added", RouteForm.new().copy(addresses = listOf(Address("phone.localhost", "prefix", "/a")), service = "shop", https = "off").body())
        until("two changes") { it.changes.size == 2 }

        val service = panel().find("services", "http", "shop")!!
        api.request("PUT", "/api/config/http/services/shop", ServiceForm.of(service).copy(servers = listOf("http://127.0.0.1:8002", "http://127.0.0.1:8001")).body())
        until("three changes") { it.changes.size == 3 }
        api.request("DELETE", "/api/changes/http/services/shop")
        until("two changes after discard") { it.changes.size == 2 }

        val result = api.obj("POST", "/api/apply")
        assertTrue(result.toString(), result.getBoolean("landed"))
        until("the applied route") { it.changes.isEmpty() && it.find("routers", "http", "phone-added")?.let { r -> r.shown == "phone.localhost/a*" && r.level == "ok" } == true }
        assertEquals(listOf("compress", "rate-limit"), panel().find("routers", "http", "shop")!!.middlewares)
        assertTrue("changes arrive as patches", patches > 0)

        until("request counts") { it.counting && (it.hits(it.find("routers", "http", "shop")!!, 0) ?: 0) > 0 }
        val visits = api.obj("GET", "/api/visits?period=1h&route=shop")
        System.getenv("TM_LIVE_DUMP")?.let {
            File(it, "state.json").writeText(state.toString())
            File(it, "visits.json").writeText(visits.toString())
        }

        api.request("POST", "/api/applied/${panel().lastApplied!!.getString("id")}/undo")
        until("the undo") { it.find("routers", "http", "phone-added") == null }

        assertTrue(answers(Api(url)))
        assertFalse(answers(Api("http://127.0.0.1:1")))
        api.request("POST", "/api/config/http/services/phone-svc", ServiceForm("", "http", true, listOf("http://127.0.0.1:8001"), check = "/", sticky = true, extra = "passHostHeader: false").body())
        api.request("POST", "/api/config/tcp/services/phone-tcp", ServiceForm("", "tcp", true, listOf("127.0.0.1:8001")).body())
        val hash = api.obj("POST", "/api/hash", JSONObject().put("password", "secret pass")).getString("hash")
        for (type in TYPES.filter { it.name != "errors" }) {
            val values = mapOf("average" to "5", "prefixes" to "/a", "sourceRange" to "10.0.0.0/8", "users" to "a:$hash", "stsSeconds" to "60", "permanent" to "true")
            api.request("POST", "/api/config/http/middlewares/phone-${type.name}", MiddlewareForm("", "http", true, type.name, values).body())
        }
        api.request("POST", "/api/config/tls/options/phone-tls", TlsForm("", true, min = "VersionTLS13", sni = true).body())
        api.request("POST", "/api/config/http/routers/phone-full", panel().newRoute().copy(addresses = listOf(Address("full.localhost")), service = "phone-svc", https = "file", ports = listOf("websecure"), options = "phone-tls", priority = "7", extra = "observability:\n  accessLogs: false").body())
        until("everything waiting") { it.changes.size == 5 + TYPES.size - 2 }
        val applied = api.obj("POST", "/api/apply")
        assertTrue(applied.toString(), applied.getBoolean("landed"))
        until("it all applied") { p ->
            p.changes.isEmpty() && p.find("routers", "http", "phone-full")?.level == "ok" &&
                TYPES.filter { it.name != "errors" }.all { p.find("middlewares", "http", "phone-${it.name}")?.level.let { l -> l != null && l != "bad" } }
        }
        for (type in TYPES.filter { it.name != "errors" }) assertEquals(type.name, MiddlewareForm.of(panel().find("middlewares", "http", "phone-${type.name}")!!).type)
        val again = RouteForm.of(panel().find("routers", "http", "phone-full")!!)
        api.request("PUT", "/api/config/http/routers/phone-full", again.body())
        api.request("PUT", "/api/config/http/services/phone-svc", ServiceForm.of(panel().find("services", "http", "phone-svc")!!).body())
        Thread.sleep(1500)
        assertEquals(panel().changes.toString(), 0, panel().changes.size)

        val test = api.obj("POST", "/api/test-address", JSONObject().put("url", "https://shop.localhost/"))
        assertTrue(test.toString(), test.getJSONArray("matches").length() > 0)
        val pems = File(System.getenv("TM_LIVE_PEMS")!!)
        api.upload("/api/certificates", emptyMap(), mapOf("certificate" to ("c.pem" to File(pems, "c.pem").readBytes()), "key" to ("k.pem" to File(pems, "k.pem").readBytes())))
        until("the certificate") { it.changes.isNotEmpty() || it.json.optJSONArray("certificates")!!.length() > 0 }
        api.request("POST", "/api/webhooks", body("name" to "n", "format" to "json", "url" to "http://127.0.0.1:8001/", "token" to ""))
        assertEquals(1, api.array("/api/webhooks").length())
        val added = api.obj("POST", "/api/people", body("name" to "Kim", "email" to "kim@example.com", "role" to "viewer"))
        val link = added.getString("setupLink")
        val start = api.obj("POST", "/api/setup/start", JSONObject().put("token", link.substringAfter("#setup-")))
        assertEquals("kim@example.com", start.getString("email"))
        for (path in listOf("/api/sessions", "/api/settings", "/api/logs/traefik?level=debug&q=", "/api/logs/requests?level=&q=")) api.obj("GET", path)
        for (path in listOf("/api/people", "/api/devices", "/api/sign-ins", "/api/plugins")) api.array(path)
        Thread.sleep(30_000 - System.currentTimeMillis() % 30_000 + 200)
        assertTrue(api.obj("POST", "/api/devices/pair", body("code" to totp(secret, System.currentTimeMillis() / 30_000))).getString("qr").startsWith("data:image/png"))
        api.request("PUT", "/api/settings/sign-in", body("keepDays" to 7))
        api.request("PUT", "/api/settings/idle", body("minutes" to 30))

        val conditions = listOf(Address("cond.localhost", also = listOf(Condition("Method", value = "get, post"), Condition("Header", true, "X-A", "1"), Condition("ClientIP", value = "10.0.0.0/8, 127.0.0.1"))))
        api.request("POST", "/api/config/http/routers/phone-cond", RouteForm.new().copy(addresses = conditions, service = "shop", https = "off").body())
        until("the conditional route") { it.find("routers", "http", "phone-cond") != null }
        val cond = panel().find("routers", "http", "phone-cond")!!
        assertEquals(cond.definition.getString("rule"), ruleFor(conditions, "http"))
        assertEquals(3, cond.addresses.single().also.size)

        val pages = MiddlewareForm("", "http", true, "errors", mapOf("status" to "500-599"), service = "shop")
        val made = api.obj("POST", "/api/error-pages", JSONObject().put("name", "phone-oops").put("html", PAGE_HTML).put("service", "shop"))
        api.request("POST", "/api/config/http/middlewares/phone-oops", pages.copy(query = made.getString("query")).body())
        until("the error page") { it.find("middlewares", "http", "phone-oops") != null }
        val saved = MiddlewareForm.of(panel().find("middlewares", "http", "phone-oops")!!)
        assertEquals("errors", saved.type)
        assertEquals(PAGE_HTML, api.obj("GET", "/api/error-pages/${saved.page}").getString("html"))

        val policy = PolicyForm(name = "Compressed", middlewares = listOf("compress"))
        assertTrue(api.obj("POST", "/api/policies/check", policy.body()).getJSONArray("breaches").length() > 0)
        api.request("POST", "/api/policies", policy.body())
        until("the policy") { it.policies.size == 1 && it.policiesOn && it.liveRoutes.any { r -> r.breaks.isNotEmpty() } }
        api.request("PUT", "/api/policies", body("on" to false))
        until("policies off") { !it.policiesOn }
        api.request("DELETE", "/api/policies/${panel().policies[0].id}")
        until("no policies") { it.policies.isEmpty() }
        api.request("PUT", "/api/settings/assist", body("on" to false, "provider" to "openai", "address" to "http://127.0.0.1:1/v1", "model" to "small", "key" to "made-up"))
        val assist = api.obj("GET", "/api/settings/assist")
        assertTrue(!assist.getBoolean("on") && assist.getBoolean("hasKey"))
        api.request("DELETE", "/api/settings/assist")
        assertTrue(!api.obj("GET", "/api/settings/assist").getBoolean("hasKey"))

        api.request("POST", "/api/devices/current/mute", JSONObject().put("key", "route|http|shop").put("minutes", 60))
        api.request("POST", "/api/sign-out")
        assertEquals(401, assertThrows(ApiError::class.java) { api.request("GET", "/api/me") }.status)
        close()
        reader.join(5000)
    }
}
