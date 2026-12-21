package io.github.therealmaxo.beamservui;

import org.json.JSONException;
import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URI;
import java.net.URISyntaxException;
import java.net.URL;
import java.util.regex.Pattern;

/** The answer of a BeamServ-UI to the question who it is. */
final class Greeting {
    private static final int PATIENCE = 8000; // milliseconds
    private static final int LONGEST = 64 << 10; // bytes; the answer has fewer than 100

    final String address;
    final String name;

    private Greeting(String address, String name) {
        this.address = address;
        this.name = name;
    }

    /** Finds the BeamServ-UI at what somebody typed. The app for computers does the same in places.go. */
    static Greeting from(String typed) throws Places.NotFound {
        typed = typed.trim();
        if (typed.contains("://")) return ask(typed);
        try {
            return ask("https://" + typed);
        } catch (Unreachable e) {
            // Passwords must not travel through the internet in the open without anybody noticing
            if (!isAtHome("http://" + typed)) throw new Places.NotFound(NO_HTTPS);
            return ask("http://" + typed);
        }
    }

    private static final String NO_HTTPS =
            "This address does not answer over HTTPS. Type http:// in front of it if you want to use it without encryption.";

    private static final class Unreachable extends Places.NotFound {
        Unreachable() {
            super("Not reachable");
        }
    }

    /** Names and addresses of the own network, where hardly anybody uses HTTPS. 100.64.0.0/10 is used by Tailscale. */
    private static final Pattern AT_HOME = Pattern.compile(
            "[^.:\\[\\]]+|.+\\.(local|lan|home|internal|arpa|box)"
                    + "|(10|127|192\\.168|169\\.254|172\\.(1[6-9]|2\\d|3[01])|100\\.(6[4-9]|[7-9]\\d|1[01]\\d|12[0-7]))\\.[\\d.]+"
                    + "|\\[(::1|f[cd][0-9a-f:]+|fe80:[0-9a-f:]+)\\]");

    static boolean isAtHome(String address) {
        String start = start(address);
        return start != null && AT_HOME.matcher(URI.create(start).getHost()).matches();
    }

    /** Scheme, name and port of an address, or null if it is none. */
    static String start(String typed) {
        try {
            URI address = new URI(typed);
            String scheme = String.valueOf(address.getScheme()).toLowerCase();
            boolean isWeb = scheme.equals("https") || scheme.equals("http");
            if (!isWeb || address.getHost() == null) return null;
            String port = address.getPort() < 0 ? "" : ":" + address.getPort();
            return scheme + "://" + address.getHost().toLowerCase() + port;
        } catch (URISyntaxException e) {
            return null;
        }
    }

    private static Greeting ask(String typed) throws Places.NotFound {
        String address = start(typed);
        if (address == null) throw new Places.NotFound("This is not an address");
        String answer;
        try {
            HttpURLConnection connection = (HttpURLConnection) new URL(address + "/api/hello").openConnection();
            connection.setConnectTimeout(PATIENCE);
            connection.setReadTimeout(PATIENCE);
            try {
                answer = connection.getResponseCode() == 200 ? read(connection.getInputStream()) : "";
            } finally {
                connection.disconnect();
            }
        } catch (IOException e) {
            throw new Unreachable();
        }
        try {
            JSONObject hello = new JSONObject(answer);
            hello.getBoolean("setup"); // only a BeamServ-UI says that
            return new Greeting(address, hello.optString("title"));
        } catch (JSONException e) {
            throw new Places.NotFound("There is no BeamServ-UI at this address");
        }
    }

    private static String read(InputStream in) throws IOException {
        ByteArrayOutputStream all = new ByteArrayOutputStream();
        byte[] piece = new byte[4096];
        for (int n; all.size() < LONGEST && (n = in.read(piece)) > 0; ) all.write(piece, 0, n);
        return all.toString("UTF-8");
    }
}
