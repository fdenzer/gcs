// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.

package com.trollworks.gcs;

import android.app.Activity;
import android.content.Intent;
import android.database.Cursor;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.provider.OpenableColumns;
import android.view.Gravity;
import android.view.WindowInsets;
import android.view.WindowManager;
import android.view.inputmethod.InputMethodManager;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.Toast;

import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.file.Files;

public final class MainActivity extends Activity {
    private static final int PICK_DOCUMENT = 1;
    private static final int CREATE_DOCUMENT = 2;

    private WorkspaceView workspace;
    private File pendingExport;

    @Override
    public void onCreate(Bundle state) {
        super.onCreate(state);
        if (state != null && state.getString("pendingExport") != null) {
            pendingExport = new File(state.getString("pendingExport"));
        }
        getWindow().setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE
                | WindowManager.LayoutParams.SOFT_INPUT_STATE_ALWAYS_HIDDEN);

        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        LinearLayout toolbar = new LinearLayout(this);
        toolbar.setGravity(Gravity.CENTER_VERTICAL);
        root.addView(toolbar);
        workspace = new WorkspaceView(this);
        root.addView(workspace, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, 0, 1));
        addButton(toolbar, R.string.open, this::pickDocument);
        addButton(toolbar, R.string.export, this::prepareExport);
        addButton(toolbar, R.string.keyboard, this::showKeyboard);
        if (Build.VERSION.SDK_INT >= 30) {
            getWindow().setDecorFitsSystemWindows(false);
            root.setOnApplyWindowInsetsListener((view, insets) -> {
                android.graphics.Insets padding = insets.getInsets(WindowInsets.Type.systemBars()
                        | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                workspace.setKeyboardVisible(insets.isVisible(WindowInsets.Type.ime()));
                view.setPadding(padding.left, padding.top, padding.right, padding.bottom);
                return insets;
            });
        }
        setContentView(root);
        workspace.requestFocus();
    }

    private void addButton(LinearLayout toolbar, int label, Runnable action) {
        Button button = new Button(this, null, android.R.attr.borderlessButtonStyle);
        button.setText(label);
        button.setOnClickListener(view -> action.run());
        button.setMinWidth(0);
        toolbar.addView(button, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1));
    }

    @Override
    protected void onResume() {
        super.onResume();
        workspace.resume();
    }

    @Override
    protected void onPause() {
        workspace.pause();
        super.onPause();
    }

    @Override
    protected void onSaveInstanceState(Bundle state) {
        super.onSaveInstanceState(state);
        if (pendingExport != null) {
            state.putString("pendingExport", pendingExport.getAbsolutePath());
        }
    }

    @Override
    public void onBackPressed() {
        workspace.escape();
    }

    private void showKeyboard() {
        workspace.requestFocus();
        getSystemService(InputMethodManager.class).showSoftInput(workspace, InputMethodManager.SHOW_IMPLICIT);
    }

    private void pickDocument() {
        Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT);
        intent.addCategory(Intent.CATEGORY_OPENABLE);
        intent.setType("*/*");
        startActivityForResult(intent, PICK_DOCUMENT);
    }

    private void prepareExport() {
        if (pendingExport != null) {
            return;
        }
        WorkspaceView.WORKSPACE.execute(() -> {
            File file = null;
            try {
                file = File.createTempFile("sheet-", ".gcs", getCacheDir());
                if (WorkspaceView.export(file)) {
                    File export = file;
                    runOnUiThread(() -> pickExportDestination(export));
                    return;
                }
                showMessage(R.string.export_failed);
            } catch (IOException | SecurityException error) {
                android.util.Log.w("GCS", "Preparing export", error);
                showMessage(R.string.export_failed);
            }
            if (file != null) {
                file.delete();
            }
        });
    }

    private void pickExportDestination(File file) {
        if (isFinishing() || isDestroyed() || pendingExport != null) {
            file.delete();
            return;
        }
        pendingExport = file;
        Intent intent = new Intent(Intent.ACTION_CREATE_DOCUMENT);
        intent.addCategory(Intent.CATEGORY_OPENABLE);
        intent.setType("application/octet-stream");
        intent.putExtra(Intent.EXTRA_TITLE, "Character.gcs");
        startActivityForResult(intent, CREATE_DOCUMENT);
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        Uri uri = resultCode == RESULT_OK && data != null ? data.getData() : null;
        if (requestCode == PICK_DOCUMENT && uri != null) {
            WorkspaceView.WORKSPACE.execute(() -> importDocument(uri));
        } else if (requestCode == CREATE_DOCUMENT && pendingExport != null) {
            File file = pendingExport;
            pendingExport = null;
            WorkspaceView.WORKSPACE.execute(() -> exportDocument(file, uri));
        }
    }

    private void importDocument(Uri uri) {
        File directory = null;
        File target = null;
        try {
            String name = displayName(uri);
            if (name == null || name.isEmpty() || name.equals(".") || name.equals("..")) {
                throw new IOException("Missing document name");
            }
            File imports = new File(getFilesDir(), "Imports");
            if (!imports.isDirectory() && !imports.mkdirs()) {
                throw new IOException("Cannot create Imports directory");
            }
            directory = Files.createTempDirectory(imports.toPath(), "document-").toFile();
            target = new File(directory, name);
            try (InputStream input = getContentResolver().openInputStream(uri);
                 OutputStream output = new FileOutputStream(target)) {
                if (input == null) {
                    throw new IOException("Cannot read document");
                }
                transfer(input, output);
            }
            WorkspaceView.open(target);
        } catch (IOException | SecurityException error) {
            if (target != null) target.delete();
            if (directory != null) directory.delete();
            android.util.Log.w("GCS", "Importing document", error);
            showMessage(R.string.open_failed);
        }
    }

    private String displayName(Uri uri) {
        String[] columns = {OpenableColumns.DISPLAY_NAME};
        try (Cursor cursor = getContentResolver().query(uri, columns, null, null, null)) {
            if (cursor != null && cursor.moveToFirst()) {
                String name = cursor.getString(0);
                if (name != null) {
                    return new File(name).getName();
                }
            }
        }
        return uri.getLastPathSegment() == null ? null : new File(uri.getLastPathSegment()).getName();
    }

    private void exportDocument(File stagedFile, Uri uri) {
        try {
            if (uri != null) {
                try (InputStream input = Files.newInputStream(stagedFile.toPath());
                     OutputStream output = getContentResolver().openOutputStream(uri, "wt")) {
                    if (output == null) {
                        throw new IOException("Cannot write document");
                    }
                    transfer(input, output);
                }
                showMessage(R.string.exported);
            }
        } catch (IOException | SecurityException error) {
            android.util.Log.w("GCS", "Exporting document", error);
            showMessage(R.string.export_failed);
        } finally {
            stagedFile.delete();
        }
    }

    private static void transfer(InputStream input, OutputStream output) throws IOException {
        byte[] buffer = new byte[64 * 1024];
        int size;
        while ((size = input.read(buffer)) != -1) {
            output.write(buffer, 0, size);
        }
    }

    private void showMessage(int message) {
        runOnUiThread(() -> Toast.makeText(this, message, Toast.LENGTH_LONG).show());
    }
}
