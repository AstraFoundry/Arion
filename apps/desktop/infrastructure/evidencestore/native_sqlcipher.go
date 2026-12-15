//go:build sqlcipher && cgo && (darwin || windows || linux)

package evidencestore

/*
#cgo CFLAGS: -DSQLITE_HAS_CODEC -DSQLITE_TEMP_STORE=3 -DSQLITE_ENABLE_FTS5 -DSQLITE_OMIT_LOAD_EXTENSION
#cgo CFLAGS: -DSQLITE_EXTRA_INIT=sqlcipher_extra_init -DSQLITE_EXTRA_INIT_MUTEXED=sqlcipher_extra_init
#cgo CFLAGS: -DSQLITE_EXTRA_SHUTDOWN=sqlcipher_extra_shutdown -DSQLITE_THREADSAFE=1
#cgo CFLAGS: -DSQLITE_DEFAULT_FILE_PERMISSIONS=0600 -DSQLCIPHER_OMIT_LOG -DSQLCIPHER_OMIT_LOG_DEVICE
#cgo darwin CFLAGS: -DSQLCIPHER_CRYPTO_CC
#cgo darwin LDFLAGS: -framework Security -framework CoreFoundation
#cgo linux CFLAGS: -DSQLCIPHER_CRYPTO_OPENSSL
#cgo linux LDFLAGS: -lcrypto -lm
#cgo windows CFLAGS: -DSQLCIPHER_CRYPTO_LIBTOMCRYPT -DSQLCIPHER_OMIT_DLLMAIN -I${SRCDIR}/../../../../third_party/libtomcrypt/src/headers
#cgo windows LDFLAGS: ${SRCDIR}/../../../../third_party/libtomcrypt/libtomcrypt.a -ladvapi32
#include <stdlib.h>
#include <stdatomic.h>
#include "../../../../third_party/sqlcipher/sqlite3.h"

typedef struct { atomic_int cancelled; } arion_progress;

static arion_progress * arion_progress_new(void) {
	arion_progress *progress = malloc(sizeof(*progress));
	if (progress) atomic_init(&progress->cancelled, 0);
	return progress;
}

static int arion_cancelled(void *value) {
	return atomic_load(&((arion_progress *)value)->cancelled);
}

static void arion_cancel(arion_progress *progress) {
	atomic_store(&progress->cancelled, 1);
}

static void arion_set_progress(sqlite3 *db, arion_progress *progress) {
	sqlite3_progress_handler(db, progress ? 1000 : 0, progress ? arion_cancelled : NULL, progress);
}

static int arion_bind_text(sqlite3_stmt *stmt, int index, const char *text, int length) {
	return sqlite3_bind_text(stmt, index, text, length, SQLITE_TRANSIENT);
}
*/
import "C"

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"unsafe"
)

type connection struct{ handle *C.sqlite3 }
type statement struct{ handle *C.sqlite3_stmt }

func nativeAvailable() bool { return true }

func openNative(ctx context.Context, path string, key []byte, existing bool) (_ database, err error) {
	filename := C.CString(path)
	defer C.free(unsafe.Pointer(filename))
	db := &connection{}
	flags := C.int(C.SQLITE_OPEN_READWRITE | C.SQLITE_OPEN_NOFOLLOW)
	if !existing {
		flags |= C.SQLITE_OPEN_CREATE
	}
	result := C.sqlite3_open_v2(filename, &db.handle, flags, nil)
	ready := false
	defer func() {
		if !ready && db.handle != nil {
			err = errors.Join(err, db.close())
		}
	}()
	if result != C.SQLITE_OK {
		return nil, sqliteError(result)
	}
	// SQLCipher's raw key format uses a 256-bit key from the OS keystore.
	raw := make([]byte, 3+hex.EncodedLen(len(key)))
	defer clear(raw)
	copy(raw, "x'")
	hex.Encode(raw[2:], key)
	raw[len(raw)-1] = '\''
	if C.sqlite3_key(db.handle, unsafe.Pointer(&raw[0]), C.int(len(raw))) != C.SQLITE_OK {
		return nil, StoreKey
	}
	var version string
	if err := db.run(ctx, "PRAGMA cipher_version", nil, func(row row) error {
		version, _, _ = strings.Cut(row.text(0), " ")
		return nil
	}); err != nil {
		return nil, err
	}
	if version != "4.21.0" {
		return nil, StoreIO
	}
	for _, pragma := range []string{"PRAGMA cipher_status", "PRAGMA cipher_use_hmac"} {
		var enabled bool
		if err := db.run(ctx, pragma, nil, func(row row) error {
			enabled = row.number(0) == 1
			return nil
		}); err != nil {
			return nil, err
		}
		if !enabled {
			return nil, StoreIO
		}
	}
	if existing {
		err := db.run(ctx, "SELECT count(*) FROM sqlite_schema", nil, nil)
		if errors.Is(err, notDatabase{}) {
			// SQLCipher returns NOTADB when its first page cannot authenticate.
			// This result can also come from damage to that page.
			return nil, StoreKey
		}
		if err != nil {
			return nil, err
		}
	}
	ready = true
	return db, nil
}

func (db *connection) run(ctx context.Context, sql string, params []any, receive func(row) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	text := C.CString(sql)
	defer C.free(unsafe.Pointer(text))
	progress := C.arion_progress_new()
	if progress == nil {
		return StoreIO
	}
	C.arion_set_progress(db.handle, progress)
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		C.arion_cancel(progress)
		close(done)
	})
	defer func() {
		if !stop() {
			<-done
		}
		C.arion_set_progress(db.handle, nil)
		C.free(unsafe.Pointer(progress))
	}()
	var stmt statement
	if result := C.sqlite3_prepare_v2(db.handle, text, -1, &stmt.handle, nil); result != C.SQLITE_OK {
		return stepError(ctx, result)
	}
	defer C.sqlite3_finalize(stmt.handle)
	if len(params) != int(C.sqlite3_bind_parameter_count(stmt.handle)) {
		return StoreIO
	}
	for index, param := range params {
		var result C.int
		switch value := param.(type) {
		case string:
			ptr := C.CString(value)
			result = C.arion_bind_text(stmt.handle, C.int(index+1), ptr, C.int(len(value)))
			C.free(unsafe.Pointer(ptr))
		case int:
			result = C.sqlite3_bind_int64(stmt.handle, C.int(index+1), C.sqlite3_int64(value))
		default:
			return StoreIO
		}
		if result != C.SQLITE_OK {
			return sqliteError(result)
		}
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		result := C.sqlite3_step(stmt.handle)
		switch result {
		case C.SQLITE_DONE:
			return nil
		case C.SQLITE_ROW:
			if receive != nil {
				if err := receive(stmt); err != nil {
					return err
				}
			}
		default:
			return stepError(ctx, result)
		}
	}
}

func (stmt statement) text(index int) string {
	ptr := C.sqlite3_column_text(stmt.handle, C.int(index))
	length := C.sqlite3_column_bytes(stmt.handle, C.int(index))
	return C.GoStringN((*C.char)(unsafe.Pointer(ptr)), length)
}

func (stmt statement) number(index int) int {
	return int(C.sqlite3_column_int64(stmt.handle, C.int(index)))
}

func (db *connection) changes() int { return int(C.sqlite3_changes(db.handle)) }
func (db *connection) close() error { return sqliteError(C.sqlite3_close(db.handle)) }

type notDatabase struct{}

func (notDatabase) Error() string { return StoreCorrupt.Error() }
func (notDatabase) Unwrap() error { return StoreCorrupt }

func stepError(ctx context.Context, result C.int) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return sqliteError(result)
}

func sqliteError(result C.int) error {
	switch result & 255 {
	case C.SQLITE_OK:
		return nil
	case C.SQLITE_NOTADB:
		return notDatabase{}
	case C.SQLITE_CORRUPT:
		return StoreCorrupt
	default:
		return StoreIO
	}
}
