// Copyright (c) 1998-2026 by Richard A. Wilkes. All rights reserved.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, version 2.0. If a copy of the MPL was not distributed with
// this file, You can obtain one at http://mozilla.org/MPL/2.0/.

#include <android/bitmap.h>
#include <jni.h>
#include <stdlib.h>
#include "_cgo_export.h"

static char *utf8(JNIEnv *env, jbyteArray input, jsize *size) {
    *size = (*env)->GetArrayLength(env, input);
    char *result = malloc((size_t)*size + 1);
    if (result != NULL) {
        (*env)->GetByteArrayRegion(env, input, 0, *size, (jbyte *)result);
        result[*size] = 0;
    }
    return result;
}

JNIEXPORT jboolean JNICALL Java_com_trollworks_gcs_WorkspaceView_start(
        JNIEnv *env, jclass type, jbyteArray home, jint width, jint height) {
    jsize size;
    char *path = utf8(env, home, &size);
    if (path == NULL) {
        return JNI_FALSE;
    }
    int result = gcsStart(path, width, height);
    free(path);
    return result != 0;
}

JNIEXPORT jboolean JNICALL Java_com_trollworks_gcs_WorkspaceView_resize(
        JNIEnv *env, jclass type, jint width, jint height) {
    return gcsResize(width, height) != 0;
}

JNIEXPORT jint JNICALL Java_com_trollworks_gcs_WorkspaceView_copyFrame(
        JNIEnv *env, jclass type, jobject bitmap, jboolean force) {
    AndroidBitmapInfo info;
    void *pixels;
    if (AndroidBitmap_getInfo(env, bitmap, &info) != ANDROID_BITMAP_RESULT_SUCCESS ||
            info.format != ANDROID_BITMAP_FORMAT_RGBA_8888 ||
            AndroidBitmap_lockPixels(env, bitmap, &pixels) != ANDROID_BITMAP_RESULT_SUCCESS) {
        return JNI_FALSE;
    }
    int result = gcsCopyFrame(pixels, info.width, info.height, info.stride, force);
    AndroidBitmap_unlockPixels(env, bitmap);
    return result;
}

JNIEXPORT void JNICALL Java_com_trollworks_gcs_WorkspaceView_pointer(
        JNIEnv *env, jclass type, jint action, jfloat x, jfloat y, jfloat dx, jfloat dy,
        jint button, jint modifiers) {
    gcsPointer(action, x, y, dx, dy, button, modifiers);
}

JNIEXPORT void JNICALL Java_com_trollworks_gcs_WorkspaceView_key(
        JNIEnv *env, jclass type, jint code, jint modifiers) {
    gcsKey(code, modifiers);
}

JNIEXPORT void JNICALL Java_com_trollworks_gcs_WorkspaceView_text(
        JNIEnv *env, jclass type, jbyteArray value) {
    jsize size;
    char *data = utf8(env, value, &size);
    if (data != NULL) {
        gcsText(data, size);
        free(data);
    }
}

JNIEXPORT void JNICALL Java_com_trollworks_gcs_WorkspaceView_openFile(
        JNIEnv *env, jclass type, jbyteArray value) {
    jsize size;
    char *path = utf8(env, value, &size);
    if (path != NULL) {
        gcsOpen(path);
        free(path);
    }
}

JNIEXPORT jboolean JNICALL Java_com_trollworks_gcs_WorkspaceView_exportSheet(
        JNIEnv *env, jclass type, jbyteArray value) {
    jsize size;
    char *path = utf8(env, value, &size);
    if (path == NULL) {
        return JNI_FALSE;
    }
    int result = gcsExportSheet(path);
    free(path);
    return result != 0;
}

JNIEXPORT void JNICALL Java_com_trollworks_gcs_WorkspaceView_saveSettings(
        JNIEnv *env, jclass type) {
    gcsSaveSettings();
}
