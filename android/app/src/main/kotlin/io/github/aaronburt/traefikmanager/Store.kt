package io.github.aaronburt.traefikmanager

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

private const val ALIAS = "session"

class Store(context: Context) {
    private val prefs = context.getSharedPreferences("session", Context.MODE_PRIVATE)

    private fun key(): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (ks.getKey(ALIAS, null) as? SecretKey)?.let { return it }
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").run {
            init(
                KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                    .build(),
            )
            generateKey()
        }
    }

    var token: String
        get() = runCatching {
            val (iv, data) = prefs.getString("token", "")!!.split(':').map { Base64.decode(it, Base64.NO_WRAP) }
            val c = Cipher.getInstance("AES/GCM/NoPadding")
            c.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, iv))
            String(c.doFinal(data))
        }.getOrDefault("")
        set(value) {
            val c = Cipher.getInstance("AES/GCM/NoPadding")
            c.init(Cipher.ENCRYPT_MODE, key())
            val data = c.doFinal(value.toByteArray())
            prefs.edit().putString("token", listOf(c.iv, data).joinToString(":") { Base64.encodeToString(it, Base64.NO_WRAP) }).apply()
        }

    var server: String
        get() = prefs.getString("server", "")!!
        set(v) = prefs.edit().putString("server", v).apply()

    var lock: Boolean
        get() = prefs.getBoolean("lock", true)
        set(v) = prefs.edit().putBoolean("lock", v).apply()

    var notify: Boolean
        get() = prefs.getBoolean("notify", false)
        set(v) = prefs.edit().putBoolean("notify", v).apply()

    var watch: Boolean
        get() = prefs.getBoolean("watch", false)
        set(v) = prefs.edit().putBoolean("watch", v).apply()

    var watchMinutes: Int
        get() = prefs.getInt("watchMinutes", 60)
        set(v) = prefs.edit().putInt("watchMinutes", v).apply()

    var missed: Boolean
        get() = prefs.getBoolean("missed", false)
        set(v) = prefs.edit().putBoolean("missed", v).apply()

    var zoom: Int
        get() = prefs.getInt("zoom", 100)
        set(v) = prefs.edit().putInt("zoom", v).apply()

    var contrast: Boolean
        get() = prefs.getBoolean("contrast", false)
        set(v) = prefs.edit().putBoolean("contrast", v).apply()

    var pushing: Boolean
        get() = prefs.getBoolean("pushing", false)
        set(v) = prefs.edit().putBoolean("pushing", v).apply()

    var seen: Set<String>?
        get() = prefs.getStringSet("seen", null)
        set(v) = prefs.edit().putStringSet("seen", v).apply()

    fun mute(key: String, until: Long) = prefs.edit().putLong("mute:$key", until).apply()
    fun muted(key: String): Boolean = prefs.getLong("mute:$key", 0) > System.currentTimeMillis()

    val signedIn: Boolean get() = server.isNotEmpty() && token.isNotEmpty()
    fun api(): Api = Api(server, token)
    fun clear() = prefs.edit().clear().apply()
}
