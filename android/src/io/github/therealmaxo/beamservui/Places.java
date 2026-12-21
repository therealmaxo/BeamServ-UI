package io.github.therealmaxo.beamservui;

import android.content.SharedPreferences;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/** Remembers the BeamServ-UIs that were used before, the last one first. */
final class Places {
    /** The message is a key of ui/static/lang. */
    static class NotFound extends Exception {
        NotFound(String message) {
            super(message);
        }
    }

    private final SharedPreferences store;

    Places(SharedPreferences store) {
        this.store = store;
    }

    synchronized JSONArray all() {
        try {
            return new JSONArray(store.getString("all", "[]"));
        } catch (JSONException e) {
            return new JSONArray();
        }
    }

    String last() {
        return store.getString("last", "");
    }

    /** Returns the address of the BeamServ-UI at what somebody typed. */
    String open(String typed) throws NotFound {
        Greeting found = Greeting.from(typed);
        JSONArray all = new JSONArray();
        try {
            all.put(new JSONObject().put("address", found.address).put("name", found.name));
        } catch (JSONException e) {
            throw new IllegalStateException(e); // only for names without a value
        }
        save(all, without(found.address), found.address);
        return found.address;
    }

    void forget(String address) {
        save(new JSONArray(), without(address), last().equals(address) ? "" : last());
    }

    private JSONArray without(String address) {
        JSONArray all = all();
        for (int i = all.length() - 1; i >= 0; i--) {
            if (all.optJSONObject(i).optString("address").equals(address)) all.remove(i);
        }
        return all;
    }

    private synchronized void save(JSONArray top, JSONArray rest, String last) {
        for (int i = 0; i < rest.length(); i++) top.put(rest.opt(i));
        store.edit().putString("all", top.toString()).putString("last", last).apply();
    }
}
