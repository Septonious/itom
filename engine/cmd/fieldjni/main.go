//go:build (android || fieldjni) && cgo

// Build with -buildmode=c-shared. Only the explicit host smoke test uses
// the fieldjni tag. The normal desktop engine never depends on JNI headers.
package main

/*
#include <jni.h>
#include <stdlib.h>

static inline int inputSize(JNIEnv *env, jbyteArray src) {
    return src == NULL ? -1 : (*env)->GetArrayLength(env,src);
}
static inline void inputBytes(JNIEnv *env, jbyteArray src, int size, void *dst) {
    (*env)->GetByteArrayRegion(env,src,0,size,(jbyte*)dst);
}
static inline jstring resultText(JNIEnv *env, const char *report) {
    return (*env)->NewStringUTF(env,report);
}
*/
import "C"

import (
	"context"
	"os"
	"unsafe"

	"itom.local/engine/field"
	"itom.local/engine/internal/fieldhost"
)

var owner fieldhost.Owner

func input(env *C.JNIEnv, value C.jbyteArray, limit int) string {
	n := C.inputSize(env, value)
	if n < 1 || int(n) > limit {
		return ""
	}
	buf := make([]byte, int(n))
	defer clear(buf)
	C.inputBytes(env, value, n, unsafe.Pointer(&buf[0]))
	return string(buf)
}

//export Java_org_itom_preview_NativeTrial_revision
func Java_org_itom_preview_NativeTrial_revision(env *C.JNIEnv, self C.jobject) C.jstring {
	text := C.CString(field.Revision)
	defer C.free(unsafe.Pointer(text))
	return C.resultText(env, text)
}

//export Java_org_itom_preview_NativeTrial_begin
func Java_org_itom_preview_NativeTrial_begin(env *C.JNIEnv, self C.jobject) C.jlong {
	return C.jlong(owner.Begin())
}

//export Java_org_itom_preview_NativeTrial_cancel
func Java_org_itom_preview_NativeTrial_cancel(env *C.JNIEnv, self C.jobject, id C.jlong) {
	owner.Cancel(int64(id))
}

//export Java_org_itom_preview_NativeTrial_execute
func Java_org_itom_preview_NativeTrial_execute(env *C.JNIEnv, self C.jobject, id C.jlong, dir, user, password, code C.jbyteArray, create C.jboolean) C.jstring {
	report := owner.Run(int64(id), func(ctx context.Context) string {
		cfg := field.Config{User: input(env, user, 254), Password: input(env, password, 512), Directory: input(env, dir, 4096), Provision: create != 0}
		if cfg.Provision && cfg.Directory != "" {
			if err := os.Mkdir(cfg.Directory, 0700); err != nil && !os.IsExist(err) {
				return "Cannot provision private trial storage."
			}
		}
		return field.Phone(ctx, cfg, input(env, code, 32)).Text()
	})
	// Only fixed report labels, ASCII build metadata and numbers cross back.
	text := C.CString(report)
	defer C.free(unsafe.Pointer(text))
	return C.resultText(env, text)
}

func main() {}
