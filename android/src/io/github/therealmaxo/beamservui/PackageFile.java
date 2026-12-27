package io.github.therealmaxo.beamservui;

import android.content.ContentProvider;
import android.content.ContentValues;
import android.content.Context;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;

import java.io.File;
import java.io.FileNotFoundException;

/** Lets Android read the downloaded version of this app, and nothing else. */
public final class PackageFile extends ContentProvider {
    static final String TYPE = "application/vnd.android.package-archive";
    static final Uri ADDRESS = Uri.parse("content://io.github.therealmaxo.beamservui.update/beamserv-ui.apk");

    static File of(Context context) {
        return new File(context.getCacheDir(), "update.apk");
    }

    @Override
    public ParcelFileDescriptor openFile(Uri address, String mode) throws FileNotFoundException {
        if (!ADDRESS.equals(address) || !"r".equals(mode)) throw new FileNotFoundException();
        return ParcelFileDescriptor.open(of(getContext()), ParcelFileDescriptor.MODE_READ_ONLY);
    }

    @Override
    public String getType(Uri address) {
        return TYPE;
    }

    @Override
    public Cursor query(Uri address, String[] columns, String selection, String[] values, String order) {
        MatrixCursor answer = new MatrixCursor(new String[] {OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE});
        answer.addRow(new Object[] {address.getLastPathSegment(), of(getContext()).length()});
        return answer;
    }

    @Override
    public boolean onCreate() {
        return true;
    }

    @Override
    public Uri insert(Uri address, ContentValues values) {
        return null;
    }

    @Override
    public int update(Uri address, ContentValues values, String selection, String[] arguments) {
        return 0;
    }

    @Override
    public int delete(Uri address, String selection, String[] arguments) {
        return 0;
    }
}
