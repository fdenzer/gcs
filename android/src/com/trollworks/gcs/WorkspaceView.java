// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.

package com.trollworks.gcs;

import android.app.Activity;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.RectF;
import android.text.InputType;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewConfiguration;
import android.view.inputmethod.BaseInputConnection;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputConnection;
import android.widget.Toast;

import java.io.File;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

final class WorkspaceView extends View {
    private static final int MOVE = 0;
    private static final int PRESS = 1;
    private static final int RELEASE = 2;
    private static final int CLICK = 3;
    private static final int SCROLL = 4;
    private static final int LEFT = 1;
    private static final int RIGHT = 2;

    // The Go workspace belongs to the Android process and survives activity recreation.
    static final ExecutorService WORKSPACE = Executors.newSingleThreadExecutor();
    private static final float MAX_WORKSPACE_DIMENSION = 1440f;

    static {
        System.loadLibrary("gcs");
    }

    private static native boolean start(byte[] home, int width, int height);
    private static native boolean resize(int width, int height);
    private static native int copyFrame(Bitmap bitmap, boolean force);
    private static native void pointer(int action, float x, float y, float dx, float dy, int button, int modifiers);
    private static native void key(int code, int modifiers);
    private static native void text(byte[] value);
    private static native void openFile(byte[] path);
    private static native boolean exportSheet(byte[] path);
    private static native void saveSettings();

    private final Paint paint = new Paint(Paint.FILTER_BITMAP_FLAG);
    private final RectF viewport = new RectF();
    private final int touchSlop;
    private final Runnable frameRequest = this::requestFrame;
    private Bitmap front;
    private Bitmap back;
    private boolean running;
    private boolean starting;
    private boolean ready;
    private boolean capturing;
    private boolean hasFrame;
    private boolean scrollGesture;
    private boolean keyboardVisible;
    private int unobscuredHeight;
    private float focusY;
    private int pressedButton;
    private float downX;
    private float downY;
    private float scrollX;
    private float scrollY;
    private long downTime;

    WorkspaceView(Activity context) {
        super(context);
        setFocusableInTouchMode(true);
        setBackgroundColor(0xff404040);
        touchSlop = ViewConfiguration.get(context).getScaledTouchSlop();
    }

    void resume() {
        running = true;
        scheduleFrame();
    }

    void pause() {
        running = false;
        removeCallbacks(frameRequest);
        WORKSPACE.execute(WorkspaceView::saveSettings);
    }

    private void startWorkspace() {
        if (starting || getWidth() == 0 || getHeight() == 0) {
            return;
        }
        starting = true;
        int heightForScale = workspaceHeight();
        float scale = workspaceScale(heightForScale);
        int width = Math.max(1, Math.round(getWidth() * scale));
        int height = Math.max(1, Math.round(heightForScale * scale));
        byte[] home = utf8(getContext().getFilesDir().getAbsolutePath());
        WORKSPACE.execute(() -> {
            boolean ok = start(home, width, height);
            post(() -> {
                if (!ok) {
                    Toast.makeText(getContext(), R.string.start_failed, Toast.LENGTH_LONG).show();
                    return;
                }
                ready = true;
                back = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888);
                front = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888);
                updateViewport();
                requestFrame();
            });
        });
    }

    @Override
    protected void onSizeChanged(int width, int height, int oldWidth, int oldHeight) {
        if (!keyboardVisible) {
            unobscuredHeight = height;
        }
        updateViewport();
        scheduleFrame();
    }

    @Override
    public void onWindowFocusChanged(boolean hasFocus) {
        super.onWindowFocusChanged(hasFocus);
        if (hasFocus) {
            scheduleFrame();
        }
    }

    void setKeyboardVisible(boolean visible) {
        if (keyboardVisible != visible) {
            keyboardVisible = visible;
            updateViewport();
            invalidate();
            scheduleFrame();
        }
    }

    private int workspaceHeight() {
        return keyboardVisible && unobscuredHeight > 0 ? unobscuredHeight : getHeight();
    }

    private float workspaceScale(int height) {
        float density = getResources().getDisplayMetrics().density;
        return Math.min(1f / density, MAX_WORKSPACE_DIMENSION / Math.max(getWidth(), height));
    }

    private void updateViewport() {
        if (front == null) {
            return;
        }
        int heightForScale = workspaceHeight();
        float scale = Math.min((float) getWidth() / front.getWidth(), (float) heightForScale / front.getHeight());
        float width = front.getWidth() * scale;
        float height = front.getHeight() * scale;
        float x = (getWidth() - width) / 2;
        float y = (heightForScale - height) / 2;
        if (keyboardVisible && height > getHeight()) {
            float margin = 32 * getResources().getDisplayMetrics().density;
            y = Math.max(getHeight() - height, Math.min(0, getHeight() - margin - focusY * scale));
        }
        viewport.set(x, y, x + width, y + height);
    }

    private void scheduleFrame() {
        removeCallbacks(frameRequest);
        if (running) {
            // The window can still be resizing as the IME is dismissed during launch.
            postDelayed(frameRequest, ready ? 0 : 120);
        }
    }

    private void requestFrame() {
        removeCallbacks(frameRequest);
        if (!running || capturing) {
            return;
        }
        if (!ready) {
            if (hasWindowFocus() && !keyboardVisible) {
                startWorkspace();
            }
            return;
        }
        int heightForScale = workspaceHeight();
        if (getWidth() == 0 || heightForScale == 0) {
            return;
        }
        float scale = workspaceScale(heightForScale);
        int width = Math.max(1, Math.round(getWidth() * scale));
        int height = Math.max(1, Math.round(heightForScale * scale));
        boolean sizeChanged = back.getWidth() != width || back.getHeight() != height;
        capturing = true;
        Bitmap destination = sizeChanged ? Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888) : back;
        boolean force = sizeChanged || !hasFrame;
        WORKSPACE.execute(() -> {
            int result = !sizeChanged || resize(width, height) ? copyFrame(destination, force) : -1;
            post(() -> {
                if (result < 0) {
                    running = false;
                    ((Activity) getContext()).finish();
                }
                if (result > 0) {
                    hasFrame = true;
                    back = sizeChanged ? Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888) : front;
                    front = destination;
                    updateViewport();
                    invalidate();
                }
                capturing = false;
                if (running) {
                    postDelayed(frameRequest, result > 0 ? 33 : 100);
                }
            });
        });
    }

    @Override
    protected void onDraw(Canvas canvas) {
        super.onDraw(canvas);
        if (front != null) {
            canvas.drawBitmap(front, null, viewport, paint);
        }
    }

    private void sendPointer(int action, float x, float y, float dx, float dy, int button, int metaState) {
        if (!ready || viewport.isEmpty()) {
            return;
        }
        float scale = front.getWidth() / viewport.width();
        float px = (x - viewport.left) * scale;
        float py = (y - viewport.top) * scale;
        int mods = modifiers(metaState);
        WORKSPACE.execute(() -> pointer(action, px, py, dx, dy, button, mods));
        requestFrame();
    }

    @Override
    public boolean onTouchEvent(MotionEvent event) {
        float x = event.getX();
        float y = event.getY();
        int meta = event.getMetaState();
        switch (event.getActionMasked()) {
            case MotionEvent.ACTION_DOWN:
                if (!ready || !viewport.contains(x, y)) {
                    return false;
                }
                requestFocus();
                downX = x;
                downY = y;
                focusY = (y - viewport.top) * front.getHeight() / viewport.height();
                downTime = event.getEventTime();
                scrollGesture = false;
                if (event.isFromSource(android.view.InputDevice.SOURCE_MOUSE)) {
                    pressedButton = (event.getButtonState() & MotionEvent.BUTTON_SECONDARY) != 0 ? RIGHT : LEFT;
                    sendPointer(PRESS, x, y, 0, 0, pressedButton, meta);
                }
                return true;
            case MotionEvent.ACTION_POINTER_DOWN:
                if (pressedButton != 0) {
                    sendPointer(RELEASE, x, y, 0, 0, pressedButton, meta);
                    pressedButton = 0;
                }
                scrollGesture = true;
                scrollX = (x + event.getX(1)) / 2;
                scrollY = (y + event.getY(1)) / 2;
                return true;
            case MotionEvent.ACTION_MOVE:
                if (event.getPointerCount() >= 2) {
                    float nextX = (x + event.getX(1)) / 2;
                    float nextY = (y + event.getY(1)) / 2;
                    float factor = 12f * getResources().getDisplayMetrics().density;
                    sendPointer(SCROLL, nextX, nextY, (nextX - scrollX) / factor,
                            (nextY - scrollY) / factor, LEFT, meta);
                    scrollX = nextX;
                    scrollY = nextY;
                } else if (!scrollGesture) {
                    if (pressedButton == 0 && Math.hypot(x - downX, y - downY) > touchSlop) {
                        pressedButton = LEFT;
                        sendPointer(PRESS, downX, downY, 0, 0, pressedButton, meta);
                    }
                    if (pressedButton != 0) {
                        sendPointer(MOVE, x, y, 0, 0, pressedButton, meta);
                    }
                }
                return true;
            case MotionEvent.ACTION_UP:
                if (pressedButton != 0) {
                    sendPointer(RELEASE, x, y, 0, 0, pressedButton, meta);
                    pressedButton = 0;
                } else if (!scrollGesture) {
                    boolean longPress = event.getEventTime() - downTime >= ViewConfiguration.getLongPressTimeout();
                    sendPointer(CLICK, x, y, 0, 0, longPress ? RIGHT : LEFT, meta);
                    if (!longPress) {
                        performClick();
                    }
                }
                return true;
            case MotionEvent.ACTION_CANCEL:
                if (pressedButton != 0) {
                    sendPointer(RELEASE, x, y, 0, 0, pressedButton, meta);
                    pressedButton = 0;
                }
                return true;
            default:
                return true;
        }
    }

    @Override
    public boolean performClick() {
        super.performClick();
        return true;
    }

    @Override
    public boolean onGenericMotionEvent(MotionEvent event) {
        if (event.getActionMasked() == MotionEvent.ACTION_SCROLL) {
            sendPointer(SCROLL, event.getX(), event.getY(), event.getAxisValue(MotionEvent.AXIS_HSCROLL),
                    event.getAxisValue(MotionEvent.AXIS_VSCROLL), LEFT, event.getMetaState());
            return true;
        }
        return super.onGenericMotionEvent(event);
    }

    @Override
    public boolean onHoverEvent(MotionEvent event) {
        if (event.getActionMasked() == MotionEvent.ACTION_HOVER_MOVE) {
            sendPointer(MOVE, event.getX(), event.getY(), 0, 0, LEFT, event.getMetaState());
        }
        return super.onHoverEvent(event);
    }

    private static int modifiers(int meta) {
        int result = 0;
        if ((meta & KeyEvent.META_SHIFT_ON) != 0) result |= 1;
        if ((meta & KeyEvent.META_CTRL_ON) != 0) result |= 2;
        if ((meta & KeyEvent.META_ALT_ON) != 0) result |= 4;
        if ((meta & KeyEvent.META_META_ON) != 0) result |= 8;
        return result;
    }

    private static int desktopKey(int code) {
        if (code >= KeyEvent.KEYCODE_A && code <= KeyEvent.KEYCODE_Z) {
            return 'A' + code - KeyEvent.KEYCODE_A;
        }
        if (code >= KeyEvent.KEYCODE_0 && code <= KeyEvent.KEYCODE_9) {
            return '0' + code - KeyEvent.KEYCODE_0;
        }
        if (code >= KeyEvent.KEYCODE_F1 && code <= KeyEvent.KEYCODE_F12) {
            return 290 + code - KeyEvent.KEYCODE_F1;
        }
        // Unison key codes for non-printing keys.
        switch (code) {
            case KeyEvent.KEYCODE_ESCAPE: return 256;
            case KeyEvent.KEYCODE_ENTER:
            case KeyEvent.KEYCODE_NUMPAD_ENTER: return 257;
            case KeyEvent.KEYCODE_TAB: return 258;
            case KeyEvent.KEYCODE_DEL: return 259;
            case KeyEvent.KEYCODE_INSERT: return 260;
            case KeyEvent.KEYCODE_FORWARD_DEL: return 261;
            case KeyEvent.KEYCODE_DPAD_RIGHT: return 262;
            case KeyEvent.KEYCODE_DPAD_LEFT: return 263;
            case KeyEvent.KEYCODE_DPAD_DOWN: return 264;
            case KeyEvent.KEYCODE_DPAD_UP: return 265;
            case KeyEvent.KEYCODE_PAGE_UP: return 266;
            case KeyEvent.KEYCODE_PAGE_DOWN: return 267;
            case KeyEvent.KEYCODE_MOVE_HOME: return 268;
            case KeyEvent.KEYCODE_MOVE_END: return 269;
            case KeyEvent.KEYCODE_SPACE: return ' ';
            case KeyEvent.KEYCODE_MINUS: return '-';
            case KeyEvent.KEYCODE_EQUALS: return '=';
            case KeyEvent.KEYCODE_COMMA: return ',';
            case KeyEvent.KEYCODE_PERIOD: return '.';
            case KeyEvent.KEYCODE_SLASH: return '/';
            default: return 0;
        }
    }

    @Override
    public boolean onKeyDown(int code, KeyEvent event) {
        int mods = modifiers(event.getMetaState());
        int keyCode = desktopKey(code);
        int unicode = event.getUnicodeChar();
        if ((mods & 14) == 0 && unicode >= 32 && unicode != 127 && Character.isValidCodePoint(unicode)) {
            sendText(new String(Character.toChars(unicode)));
            return true;
        }
        if (keyCode != 0) {
            sendKey(keyCode, mods);
            return true;
        }
        return super.onKeyDown(code, event);
    }

    private void sendKey(int code, int mods) {
        if (ready) {
            WORKSPACE.execute(() -> key(code, mods));
            requestFrame();
        }
    }

    void escape() {
        sendKey(256, 0);
    }

    private void sendText(CharSequence value) {
        if (ready && value.length() != 0) {
            byte[] data = utf8(value.toString());
            WORKSPACE.execute(() -> text(data));
            requestFrame();
        }
    }

    @Override
    public boolean onCheckIsTextEditor() {
        return true;
    }

    @Override
    public InputConnection onCreateInputConnection(EditorInfo info) {
        info.inputType = InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
                | InputType.TYPE_TEXT_FLAG_MULTI_LINE;
        info.imeOptions = EditorInfo.IME_FLAG_NO_EXTRACT_UI;
        return new BaseInputConnection(this, true) {
            private CharSequence composing = "";

            @Override
            public boolean setComposingText(CharSequence value, int newCursorPosition) {
                composing = value.toString();
                return true;
            }

            @Override
            public boolean commitText(CharSequence value, int newCursorPosition) {
                composing = "";
                sendText(value);
                return true;
            }

            @Override
            public boolean finishComposingText() {
                sendText(composing);
                composing = "";
                return true;
            }

            @Override
            public boolean deleteSurroundingText(int beforeLength, int afterLength) {
                if (composing.length() != 0) {
                    return true;
                }
                StringBuilder deletes = new StringBuilder();
                for (int i = 0; i < beforeLength; i++) deletes.append('\b');
                for (int i = 0; i < afterLength; i++) deletes.append('\u007f');
                sendText(deletes);
                return true;
            }

            @Override
            public boolean deleteSurroundingTextInCodePoints(int beforeLength, int afterLength) {
                return deleteSurroundingText(beforeLength, afterLength);
            }

            @Override
            public boolean sendKeyEvent(KeyEvent event) {
                return event.getAction() != KeyEvent.ACTION_DOWN || onKeyDown(event.getKeyCode(), event);
            }
        };
    }

    static void open(File file) {
        openFile(utf8(file.getAbsolutePath()));
    }

    static boolean export(File file) {
        return exportSheet(utf8(file.getAbsolutePath()));
    }

    private static byte[] utf8(String value) {
        return value.getBytes(StandardCharsets.UTF_8);
    }
}
