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
        api.request("PUT", "/api/config/http/services/shop", serviceBody(service, listOf("http://127.0.0.1:8002", "http://127.0.0.1:8001")))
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

        api.request("POST", "/api/devices/current/mute", JSONObject().put("key", "route|http|shop").put("minutes", 60))
        api.request("POST", "/api/sign-out")
        assertEquals(401, assertThrows(ApiError::class.java) { api.request("GET", "/api/me") }.status)
        close()
        reader.join(5000)
    }
}
