package io.github.therealmaxo.beamservui;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Context;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.net.Uri;

import org.json.JSONException;
import org.json.JSONObject;

import java.io.DataInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.Locale;
import java.util.function.Consumer;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Asks GitHub once a day whether there is a newer version of this app and offers to download it. */
final class Updates {
    private static final String LATEST = "https://github.com/therealmaxo/BeamServ-UI/releases/latest";
    private static final Uri FILE = Uri.parse(LATEST + "/download/beamserv-ui-app-android.apk");
    private static final long DAY = 24 * 60 * 60 * 1000; // milliseconds
    private static final int PATIENCE = 8000;

    private final Activity activity;
    private final SharedPreferences store;
    private final Consumer<Uri> download;

    Updates(Activity activity, Consumer<Uri> download) {
        this.activity = activity;
        this.download = download;
        store = activity.getSharedPreferences("updates", Context.MODE_PRIVATE);
    }

    void look() {
        long now = System.currentTimeMillis();
        if (Math.abs(now - store.getLong("asked", 0)) < DAY) return;
        store.edit().putLong("asked", now).apply();
        new Thread(() -> {
            String latest = latest();
            if (latest == null || codeOf(latest) <= installed() || latest.equals(store.getString("declined", ""))) return;
            activity.runOnUiThread(() -> offer(latest));
        }).start();
    }

    /** GitHub answers with the address of the newest version, which ends with its name. */
    private static String latest() {
        try {
            HttpURLConnection connection = (HttpURLConnection) new URL(LATEST).openConnection();
            connection.setInstanceFollowRedirects(false);
            connection.setConnectTimeout(PATIENCE);
            connection.setReadTimeout(PATIENCE);
            try {
                return versionIn(connection.getHeaderField("Location"));
            } finally {
                connection.disconnect();
            }
        } catch (IOException e) {
            return null; // tomorrow is another day
        }
    }

    static String versionIn(String address) {
        Matcher tag = Pattern.compile("/tag/v(\\d{1,3}\\.\\d{1,2}\\.\\d{1,2})$").matcher(String.valueOf(address));
        return tag.find() ? tag.group(1) : null;
    }

    /** The same number that android/build.sh gives a version. */
    static long codeOf(String version) {
        String[] part = version.split("\\.");
        return Long.parseLong(part[0]) * 10000 + Long.parseLong(part[1]) * 100 + Long.parseLong(part[2]);
    }

    private long installed() {
        try {
            return activity.getPackageManager().getPackageInfo(activity.getPackageName(), 0).getLongVersionCode();
        } catch (PackageManager.NameNotFoundException e) {
            throw new IllegalStateException(e); // it is this app
        }
    }

    void offer(String version) {
        if (activity.isFinishing() || activity.isDestroyed()) return;
        new AlertDialog.Builder(activity)
                .setTitle(text("patterns", "BeamServ-UI {x} is available").replace("{x}", version))
                .setPositiveButton(text("words", "Download"), (dialog, button) -> download.accept(FILE))
                .setNegativeButton(android.R.string.cancel, (dialog, button) -> store.edit().putString("declined", version).apply())
                .show();
    }

    /** Takes the translation from ui/static/lang. */
    private String text(String section, String english) {
        try (InputStream file = activity.getAssets().open("static/lang/" + Locale.getDefault().getLanguage() + ".json")) {
            byte[] content = new byte[file.available()]; // all of it, as it is an asset
            new DataInputStream(file).readFully(content);
            return new JSONObject(new String(content, StandardCharsets.UTF_8)).getJSONObject(section).optString(english, english);
        } catch (IOException | JSONException e) {
            return english;
        }
    }
}
