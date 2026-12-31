package io.github.aaronburt.traefikmanager

import org.json.JSONArray
import org.json.JSONObject
import org.json.JSONTokener
import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder

class ApiError(val status: Int, message: String, val problems: List<String> = emptyList()) : IOException(message)

fun enc(s: String): String = URLEncoder.encode(s, "UTF-8").replace("+", "%20")

fun normaliseServer(typed: String): String {
    var s = typed.trim().trimEnd('/')
    if (s.isEmpty()) return s
    if (!s.contains("://")) s = "https://$s"
    return s
}

class Api(val server: String, var token: String = "") {

    private fun open(method: String, path: String, background: Boolean): HttpURLConnection {
        val c = URL(server + path).openConnection() as HttpURLConnection
        c.requestMethod = method
        c.instanceFollowRedirects = false
        c.connectTimeout = 10_000
        c.readTimeout = 90_000
        if (token.isNotEmpty()) c.setRequestProperty("Authorization", "Bearer $token")
        if (background) c.setRequestProperty("X-Background", "1")
        return c
    }

    fun upload(path: String, fields: Map<String, String>, files: Map<String, Pair<String, ByteArray>>) {
        val edge = "tm" + System.nanoTime().toString(16)
        val body = java.io.ByteArrayOutputStream()
        fun line(s: String) = body.write((s + "\r\n").toByteArray())
        fun part(name: String, file: String?, data: ByteArray) {
            line("--$edge")
            line("Content-Disposition: form-data; name=\"$name\"" + if (file != null) "; filename=\"${file.replace("\"", "")}\"" else "")
            line("")
            body.write(data)
            line("")
        }
        fields.forEach { (name, value) -> part(name, null, value.toByteArray()) }
        files.forEach { (name, file) -> part(name, file.first, file.second) }
        line("--$edge--")
        send("POST", path, "multipart/form-data; boundary=$edge", body.toByteArray(), false)
    }

    private fun failure(status: Int, body: String): ApiError {
        val o = runCatching { JSONObject(body) }.getOrNull()
        val problems = o?.optJSONArray("problems")?.objects()?.map { it.optString("message") } ?: emptyList()
        val message = o?.optString("error").orEmpty()
        return ApiError(status, message.ifEmpty { "The panel can't be reached ($status)." }, problems)
    }

    fun request(method: String, path: String, body: JSONObject? = null, background: Boolean = false): Any? =
        send(method, path, "application/json", body?.toString()?.toByteArray(), background)

    private fun send(method: String, path: String, type: String, body: ByteArray?, background: Boolean): Any? {
        try {
            val c = open(method, path, background)
            if (body != null) {
                c.doOutput = true
                c.setRequestProperty("Content-Type", type)
                c.outputStream.use { it.write(body) }
            }
            val status = c.responseCode
            val stream: InputStream? = if (status < 400) c.inputStream else c.errorStream
            val text = stream?.bufferedReader()?.use { it.readText() }.orEmpty()
            if (status !in 200..299) throw failure(status, text)
            return if (text.isBlank()) null else JSONTokener(text).nextValue()
        } catch (e: ApiError) {
            throw e
        } catch (e: Exception) {
            throw ApiError(0, "The panel can't be reached. Check the address and your connection.")
        }
    }

    fun obj(method: String, path: String, body: JSONObject? = null, background: Boolean = false): JSONObject =
        request(method, path, body, background) as? JSONObject
            ?: throw ApiError(0, "That address did not answer like a Traefik Manager.")

    fun array(path: String): JSONArray = request("GET", path) as? JSONArray ?: JSONArray()

    fun stream(onConnect: (close: () -> Unit) -> Unit, onMessage: (JSONObject) -> Unit) {
        val c = open("GET", "/api/events", true)
        c.readTimeout = 10_000
        try {
            onConnect { c.disconnect() }
            val status = c.responseCode
            if (status != 200) throw failure(status, c.errorStream?.bufferedReader()?.readText().orEmpty())
            c.inputStream.bufferedReader().use { r ->
                while (true) {
                    val line = r.readLine() ?: break
                    if (line.startsWith("data: ")) onMessage(JSONObject(line.substring(6)))
                }
            }
        } finally {
            c.disconnect()
        }
    }

    fun passwordStep(user: String, password: String): String =
        obj("POST", "/api/sign-in", JSONObject().put("user", user).put("password", password)).getString("token")

    fun codeStep(half: String, code: String, device: String): String =
        obj("POST", "/api/sign-in/code", JSONObject().put("token", half).put("code", code).put("device", device))
            .optString("token").ifEmpty { throw ApiError(0, "Update Traefik Manager on your server to use the app.") }

    fun claim(code: String, name: String): String =
        obj("POST", "/api/devices/claim", JSONObject().put("code", code).put("name", name)).getString("token")
}
