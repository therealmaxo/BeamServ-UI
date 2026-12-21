package io.github.therealmaxo.beamservui;

import java.io.UnsupportedEncodingException;
import java.net.URLDecoder;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Finds out how a download is called. */
final class FileName {
    private static final Pattern ENCODED = Pattern.compile("filename\\*\\s*=\\s*utf-8''([^;\\s]+)", Pattern.CASE_INSENSITIVE);
    private static final Pattern PLAIN = Pattern.compile("filename\\s*=\\s*(?:\"((?:[^\"\\\\]|\\\\.)*)\"|([^;\\s]+))", Pattern.CASE_INSENSITIVE);

    private FileName() {}

    static String of(String address, String disposition) {
        String name = disposition == null ? null : named(disposition);
        if (name == null) name = decode(address.replaceFirst("[?#].*", ""));
        name = name.substring(name.lastIndexOf('/') + 1).replaceAll("[\\\\:*?\"<>|\\p{Cntrl}]", "_");
        return name.isEmpty() || name.startsWith(".") ? "download" + name : name;
    }

    private static String named(String disposition) {
        Matcher encoded = ENCODED.matcher(disposition);
        if (encoded.find()) return decode(encoded.group(1));
        Matcher plain = PLAIN.matcher(disposition);
        if (!plain.find()) return null;
        return plain.group(1) != null ? plain.group(1).replaceAll("\\\\(.)", "$1") : plain.group(2);
    }

    private static String decode(String text) {
        try {
            return URLDecoder.decode(text.replace("+", "%2B"), "UTF-8");
        } catch (UnsupportedEncodingException | IllegalArgumentException e) {
            return text;
        }
    }
}
