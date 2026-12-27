package io.github.therealmaxo.beamservui;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;

import org.json.JSONException;
import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.DataInputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.Locale;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Asks GitHub once a day whether there is a newer version of this app, downloads it and hands it to Android,
 * which asks before it installs anything. The first page shows how far it is, see ui/static/start/start.js.
 */
final class Updates {
    static final String RELEASES = "https://github.com/therealmaxo/BeamServ-UI/releases/";
    private static final String FILE = "beamserv-ui-app-android.apk";
    private static final long DAY = 24 * 60 * 60 * 1000; // milliseconds
    private static final int PATIENCE = 8000;
    private static final double DOWNLOADED = 0.9; // the part of an update that is done after the download

    private final Activity activity;
    private final Runnable watch; // shows the progress
    private final String releases;
    private final SharedPreferences store;
    private final File file;

    private String step = ""; // empty if there is no update going on
    private double part;
    private String error = "";
    private boolean asking; // Android shows its own window

    Updates(Activity activity, String releases, Runnable watch) {
        this.activity = activity;
        this.releases = releases;
        this.watch = watch;
        store = activity.getSharedPreferences("updates", Context.MODE_PRIVATE);
        file = PackageFile.of(activity);
    }

    void look() {
        long now = System.currentTimeMillis();
        if (Math.abs(now - store.getLong("asked", 0)) < DAY) return;
        store.edit().putLong("asked", now).apply();
        new Thread(() -> {
            String latest = latest();
            if (latest == null) return;
            store.edit().putString("latest", latest).apply();
            if (newer().isEmpty() || latest.equals(store.getString("declined", ""))) return;
            activity.runOnUiThread(() -> offer(latest));
        }).start();
    }

    /** The version that could be installed, or nothing. */
    String newer() {
        String latest = store.getString("latest", "");
        return !latest.isEmpty() && codeOf(latest) > installed() ? latest : "";
    }

    /** The version that was just installed, or nothing. Only answers once. */
    String justInstalled() {
        String wanted = store.getString("wanted", "");
        if (wanted.isEmpty() || codeOf(wanted) != installed()) return "";
        store.edit().remove("wanted").apply();
        file.delete();
        return wanted;
    }

    /** GitHub answers with the address of the newest version, which ends with its name. */
    private String latest() {
        try {
            HttpURLConnection connection = connect(releases + "latest");
            connection.setInstanceFollowRedirects(false);
            try {
                return versionIn(connection.getHeaderField("Location"));
            } finally {
                connection.disconnect();
            }
        } catch (IOException e) {
            return null; // tomorrow is another day
        }
    }

    private static HttpURLConnection connect(String address) throws IOException {
        HttpURLConnection connection = (HttpURLConnection) new URL(address).openConnection();
        connection.setConnectTimeout(PATIENCE);
        connection.setReadTimeout(PATIENCE);
        return connection;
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
                .setPositiveButton(text("words", "Update now"), (dialog, button) -> {
                    install();
                    watch.run();
                })
                .setNegativeButton(android.R.string.cancel, (dialog, button) -> store.edit().putString("declined", version).apply())
                .show();
    }

    // ---------------------------------------------------------------- Installing. The steps are called as in internal/update/state.go

    /** Begins, unless it is going on already. */
    void install() {
        String version = newer();
        synchronized (this) {
            if (version.isEmpty() || !step.isEmpty()) return;
            asking = false;
        }
        show("Starting", 0, "");
        new Thread(() -> {
            try {
                download(releases + "download/v" + version + "/");
                store.edit().putString("wanted", version).apply();
                show("Confirm the installation", DOWNLOADED, "");
                activity.runOnUiThread(this::handOver);
            } catch (IOException e) {
                show("", 0, e instanceof Refused ? e.getMessage() : "The download broke off");
            }
        }).start();
    }

    private static final class Refused extends IOException {
        Refused(String message) {
            super(message);
        }
    }

    private void download(String folder) throws IOException {
        String wanted = checksum(folder);
        MessageDigest digest = sha256();
        HttpURLConnection connection = connect(folder + FILE);
        try (InputStream in = connection.getInputStream(); OutputStream out = new FileOutputStream(file)) {
            double size = Math.max(1, connection.getContentLengthLong());
            byte[] buffer = new byte[64 * 1024];
            long done = 0;
            for (int n; (n = in.read(buffer)) > 0; ) {
                out.write(buffer, 0, n);
                digest.update(buffer, 0, n);
                done += n;
                show("Downloading", Math.min(1, done / size) * DOWNLOADED, "");
            }
        } finally {
            connection.disconnect();
        }
        if (!hex(digest.digest()).equals(wanted)) {
            file.delete();
            throw new Refused("The checksum is wrong");
        }
    }

    private static String checksum(String folder) throws IOException {
        HttpURLConnection connection = connect(folder + "SHA256SUMS");
        try (BufferedReader lines = new BufferedReader(new InputStreamReader(connection.getInputStream(), StandardCharsets.UTF_8))) {
            for (String line; (line = lines.readLine()) != null; ) {
                if (line.endsWith("  " + FILE)) return line.substring(0, line.indexOf(' '));
            }
        } finally {
            connection.disconnect();
        }
        throw new Refused("There is no version for this system");
    }

    private static MessageDigest sha256() {
        try {
            return MessageDigest.getInstance("SHA-256");
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e); // every Android has it
        }
    }

    private static String hex(byte[] bytes) {
        StringBuilder text = new StringBuilder();
        for (byte b : bytes) text.append(String.format("%02x", b));
        return text.toString();
    }

    /** Android asks whether it may replace the app. If so, this process ends. */
    private void handOver() {
        Intent open = new Intent(Intent.ACTION_VIEW)
                .setDataAndType(PackageFile.ADDRESS, PackageFile.TYPE)
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_ACTIVITY_NEW_TASK);
        try {
            activity.startActivity(open);
            asking = true;
        } catch (ActivityNotFoundException e) {
            show("", 0, "The installation was not confirmed");
        }
    }

    /** Somebody comes back to the app. If this process still lives, the app was not replaced. */
    void returned() {
        if (!asking) return;
        asking = false;
        show("", 0, "The installation was not confirmed");
    }

    private synchronized void show(String step, double part, String error) {
        this.step = step;
        this.part = part;
        this.error = error;
    }

    synchronized JSONObject state() throws JSONException {
        JSONObject progress = new JSONObject().put("step", step).put("part", part).put("error", error);
        return new JSONObject().put("version", newer()).put("progress", progress);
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
