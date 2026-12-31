package io.github.aaronburt.traefikmanager

import androidx.compose.runtime.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

class Remote(val data: Any?, val error: String) {
    val obj: JSONObject? get() = data as? JSONObject
    val list: List<JSONObject> get() = (data as? JSONArray)?.objects().orEmpty()
}

@Composable
fun remote(m: Model, path: String, every: Long = 0): Remote {
    var data by remember(path) { mutableStateOf<Any?>(null) }
    var error by remember(path) { mutableStateOf("") }
    LaunchedEffect(path, m.ticks, every) {
        while (true) {
            try {
                data = withContext(Dispatchers.IO) { m.store.api().request("GET", path, background = every > 0) }
                error = ""
            } catch (e: ApiError) {
                if (e.status == 401) m.lost()
                error = e.message.orEmpty()
            }
            if (every <= 0) break
            delay(every)
        }
    }
    return Remote(data, error)
}
