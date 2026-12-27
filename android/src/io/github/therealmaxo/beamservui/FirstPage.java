package io.github.therealmaxo.beamservui;

import android.content.Context;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.webkit.WebResourceResponse;

import org.json.JSONException;
import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.Collections;
import java.util.UUID;

/** Delivers the files of ui/static and answers the requests of ui/static/start/start.js, without any network. */
final class FirstPage {
    private static final String HOST = "appassets.androidplatform.net"; // reserved by Google for this purpose

    private final Context context;
    private final Places places;
    private final Updates updates;
    private final String folder = "/" + UUID.randomUUID() + "/"; // so that other websites cannot ask anything
    private volatile String chosen = "";
    private volatile String notice;

    FirstPage(Context context, Updates updates) {
        this.context = context;
        this.updates = updates;
        places = new Places(context.getSharedPreferences("places", Context.MODE_PRIVATE));
    }

    /** Opens the last place by itself. */
    String address() {
        return "https://" + HOST + folder + "start/index.html";
    }

    String addressToChoose() {
        return address() + "#choose";
    }

    String addressOfUpdate() {
        return address() + "#update";
    }

    void setNotice(String text) {
        notice = text;
    }

    boolean owns(Uri address) {
        return HOST.equals(address.getAuthority());
    }

    /** Whether this is the first page and it goes on to the last place by itself. */
    boolean leadsOn(Uri address) {
        return owns(address) && address.getFragment() == null && !places.last().isEmpty();
    }

    /** Whether this address belongs to the BeamServ-UI that was opened last. */
    boolean isChosen(Uri address) {
        return chosen.equals(address.getScheme() + "://" + address.getAuthority());
    }

    WebResourceResponse answer(Uri address) {
        if (!owns(address)) return null;
        String path = String.valueOf(address.getPath());
        if (!path.startsWith(folder)) return notFound();
        path = path.substring(folder.length());
        return path.startsWith("api/") ? reply(path.substring(4), address) : file(path);
    }

    private WebResourceResponse file(String path) {
        try {
            InputStream content = context.getAssets().open("static/" + path);
            return new WebResourceResponse(typeOf(path), "utf-8", content);
        } catch (IOException e) {
            return notFound();
        }
    }

    private static String typeOf(String path) {
        switch (path.substring(path.lastIndexOf('.') + 1)) {
            case "html": return "text/html";
            case "js": return "text/javascript";
            case "css": return "text/css";
            case "json": return "application/json";
            case "svg": return "image/svg+xml";
            case "woff2": return "font/woff2";
            default: return "application/octet-stream";
        }
    }

    private static WebResourceResponse notFound() {
        InputStream nothing = new ByteArrayInputStream(new byte[0]);
        return new WebResourceResponse("text/plain", "utf-8", 404, "Not Found", Collections.emptyMap(), nothing);
    }

    private WebResourceResponse reply(String question, Uri address) {
        JSONObject reply = new JSONObject();
        try {
            try {
                fill(reply, question, address);
            } catch (Places.NotFound e) {
                reply.put("error", e.getMessage());
            }
        } catch (JSONException e) {
            throw new IllegalStateException(e); // only for names without a value
        }
        byte[] text = reply.toString().getBytes(StandardCharsets.UTF_8);
        return new WebResourceResponse("application/json", "utf-8", new ByteArrayInputStream(text));
    }

    private void fill(JSONObject reply, String question, Uri address) throws JSONException, Places.NotFound {
        switch (question) {
            case "state":
                reply.put("version", version()).put("canHost", false).put("places", places.all()).put("last", places.last());
                reply.put("notice", notice).put("update", updates.newer()).put("updated", updates.justInstalled());
                notice = null;
                break;
            case "open":
                chosen = places.open(String.valueOf(address.getQueryParameter("address")));
                reply.put("address", chosen);
                break;
            case "forget":
                places.forget(address.getQueryParameter("address"));
                break;
            case "install":
                updates.install();
                break;
            case "update":
                JSONObject state = updates.state();
                reply.put("version", state.get("version")).put("progress", state.get("progress"));
                break;
            default:
                reply.put("error", "Not found");
        }
    }

    private String version() {
        try {
            return context.getPackageManager().getPackageInfo(context.getPackageName(), 0).versionName;
        } catch (PackageManager.NameNotFoundException e) {
            throw new IllegalStateException(e); // it is this app
        }
    }
}
