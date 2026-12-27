package io.github.therealmaxo.beamservui;

import android.app.Activity;
import android.app.DownloadManager;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.Intent;
import android.graphics.Color;
import android.graphics.Insets;
import android.net.Uri;
import android.os.Bundle;
import android.os.Environment;
import android.view.HapticFeedbackConstants;
import android.view.View;
import android.view.ViewTreeObserver;
import android.view.WindowInsets;
import android.webkit.CookieManager;
import android.webkit.JavascriptInterface;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.ValueCallback;
import android.webkit.WebBackForwardList;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;

/** The only screen. It shows the first page, where you choose a BeamServ-UI, and then the website of that one. */
public class MainActivity extends Activity {
    private static final int CHOOSE_FILES = 1;
    private static final int LONGEST_START = 2000; // milliseconds

    private WebView view;
    private FrameLayout frame;
    private FirstPage first;
    private Updates updates;
    private boolean started; // there is a page to look at
    private ValueCallback<Uri[]> chosenFiles; // waits for an answer while files are being chosen

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        updates = new Updates(this, Updates.RELEASES, () -> view.loadUrl(first.addressOfUpdate()));
        first = new FirstPage(this, updates);

        view = new WebView(this);
        view.setBackgroundColor(Color.TRANSPARENT); // shows the colour of the frame
        view.setOverScrollMode(View.OVER_SCROLL_NEVER);
        view.setVerticalScrollBarEnabled(false);
        WebSettings settings = view.getSettings();
        settings.setJavaScriptEnabled(true);
        settings.setDomStorageEnabled(true);
        settings.setAllowFileAccess(false);
        settings.setAllowContentAccess(false);
        settings.setTextZoom(100); // the same size as in the browser
        view.setWebViewClient(new Pages());
        view.setWebChromeClient(new Files());
        view.setDownloadListener((address, browser, disposition, type, size) -> download(address, browser, disposition, type));
        view.addJavascriptInterface(new App(), "beamservApp"); // see ui/static/lib/app.js

        frame = new FrameLayout(this);
        frame.setBackgroundColor(getColor(R.color.ground));
        frame.addView(view);
        frame.setOnApplyWindowInsetsListener((f, insets) -> {
            // Keeps the website clear of the system bars, the camera and the keyboard
            Insets free = insets.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
            f.setPadding(free.left, free.top, free.right, free.bottom);
            return WindowInsets.CONSUMED;
        });
        getWindow().setDecorFitsSystemWindows(false); // the frame reaches behind the system bars
        setContentView(frame);
        keepIconUntilStarted();
        view.loadUrl(first.address());
    }

    /** Android shows the icon of the app until something is drawn. An empty page would only flicker in between. */
    private void keepIconUntilStarted() {
        frame.postDelayed(() -> started = true, LONGEST_START);
        frame.getViewTreeObserver().addOnPreDrawListener(new ViewTreeObserver.OnPreDrawListener() {
            @Override
            public boolean onPreDraw() {
                if (started) frame.getViewTreeObserver().removeOnPreDrawListener(this);
                return started;
            }
        });
    }

    @Override
    protected void onStart() {
        super.onStart();
        updates.look();
    }

    @Override
    protected void onResume() {
        super.onResume();
        updates.returned();
    }

    /** What the website may call. Every website shown here can do that, so it is nothing that could do harm. */
    private final class App {
        @JavascriptInterface
        public void start() {
            runOnUiThread(() -> view.loadUrl(first.addressToChoose()));
        }

        @JavascriptInterface
        public void tick(boolean strong) {
            int kind = strong ? HapticFeedbackConstants.LONG_PRESS : HapticFeedbackConstants.CLOCK_TICK;
            runOnUiThread(() -> view.performHapticFeedback(kind));
        }

        /** Colours what is behind the system bars like the page. */
        @JavascriptInterface
        public void paint(String colour) {
            if (!String.valueOf(colour).matches("#[0-9a-fA-F]{6}")) return;
            runOnUiThread(() -> frame.setBackgroundColor(Color.parseColor(colour)));
        }
    }

    private final class Pages extends WebViewClient {
        @Override
        public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest request) {
            return first.answer(request.getUrl()); // null for everything else
        }

        @Override
        public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest request) {
            Uri target = request.getUrl();
            String now = Uri.parse(String.valueOf(v.getUrl())).getAuthority();
            boolean belongsHere = request.isRedirect() || first.isChosen(target) || target.getAuthority() != null && target.getAuthority().equals(now);
            if (belongsHere) return false;
            openOutside(target);
            return true;
        }

        @Override
        public void onPageFinished(WebView v, String address) {
            // The first page often only leads on to the last place
            if (!first.leadsOn(Uri.parse(address))) started = true;
        }

        @Override
        public void onReceivedError(WebView v, WebResourceRequest request, WebResourceError error) {
            if (!request.isForMainFrame()) return;
            first.setNotice("Not reachable");
            v.post(() -> v.loadUrl(first.addressToChoose()));
        }

        @Override
        public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail detail) {
            recreate(); // Android took the memory away, so start again instead of crashing
            return true;
        }
    }

    private final class Files extends WebChromeClient {
        @Override
        public boolean onShowFileChooser(WebView v, ValueCallback<Uri[]> answer, FileChooserParams wanted) {
            answerWith(null);
            chosenFiles = answer;
            Intent choose = new Intent(Intent.ACTION_OPEN_DOCUMENT)
                    .addCategory(Intent.CATEGORY_OPENABLE)
                    .setType("*/*")
                    .putExtra(Intent.EXTRA_ALLOW_MULTIPLE, wanted.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE);
            try {
                startActivityForResult(choose, CHOOSE_FILES);
            } catch (ActivityNotFoundException e) {
                answerWith(null);
            }
            return true;
        }
    }

    @Override
    protected void onActivityResult(int request, int result, Intent data) {
        if (request != CHOOSE_FILES) return;
        if (result != RESULT_OK || data == null) {
            answerWith(null);
            return;
        }
        ClipData several = data.getClipData();
        if (several == null) {
            answerWith(data.getData() == null ? null : new Uri[] {data.getData()});
            return;
        }
        Uri[] files = new Uri[several.getItemCount()];
        for (int i = 0; i < files.length; i++) files[i] = several.getItemAt(i).getUri();
        answerWith(files);
    }

    private void answerWith(Uri[] files) {
        if (chosenFiles != null) chosenFiles.onReceiveValue(files);
        chosenFiles = null;
    }

    /** Hands the file over to the downloads of Android, which go on when the app is closed. */
    private void download(String address, String browser, String disposition, String type) {
        String name = FileName.of(address, disposition);
        DownloadManager.Request request = new DownloadManager.Request(Uri.parse(address))
                .setTitle(name)
                .setMimeType(type)
                .addRequestHeader("User-Agent", browser)
                .setDestinationInExternalPublicDir(Environment.DIRECTORY_DOWNLOADS, name)
                .setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED);
        String cookies = CookieManager.getInstance().getCookie(address);
        if (cookies != null) request.addRequestHeader("Cookie", cookies);
        getSystemService(DownloadManager.class).enqueue(request);
    }

    private void openOutside(Uri address) {
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, address).addCategory(Intent.CATEGORY_BROWSABLE));
        } catch (ActivityNotFoundException e) {
            // there is no app for such a link
        }
    }

    /** Closes a sheet, goes back within the website, or leaves the app. */
    @Override
    public void onBackPressed() {
        view.evaluateJavascript("!!window.beamservPage && beamservPage.back()", closed -> {
            if ("true".equals(closed)) return;
            WebBackForwardList pages = view.copyBackForwardList();
            int before = pages.getCurrentIndex() - 1;
            // The first page would only lead to the same place again
            if (before >= 0 && !first.owns(Uri.parse(pages.getItemAtIndex(before).getUrl()))) view.goBack();
            else moveTaskToBack(true);
        });
    }

    @Override
    protected void onPause() {
        super.onPause();
        CookieManager.getInstance().flush(); // otherwise a sign-in of the last seconds could get lost
    }

    @Override
    protected void onDestroy() {
        ((FrameLayout) view.getParent()).removeView(view);
        view.destroy();
        super.onDestroy();
    }
}
