//go:build darwin

package voxt

/*
#cgo darwin LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>
#include <string.h>

extern void kpVoxtRow(char *id, long long created_at, char *app_name, char *app_bundle,
                      char *result_text, char *raw_text, long long audio_ms);

static int kp_voxt_callback(void *unused, int columns, char **values, char **names) {
    (void)unused;
    (void)names;
    if (columns >= 7) {
        kpVoxtRow(values[0], atoll(values[1]), values[2], values[3], values[4], values[5], atoll(values[6]));
    }
    return 0;
}

static int kp_voxt_col_check(void *arg, int columns, char **values, char **names) {
    (void)names;
    int *has_bundle = (int *)arg;
    if (columns >= 2 && values[1] != NULL && strcmp(values[1], "app_bundle") == 0) {
        *has_bundle = 1;
    }
    return 0;
}

static int kp_voxt_sync(char *uri, char **error_message) {
    sqlite3 *database = NULL;
    int result = sqlite3_open_v2(uri, &database, SQLITE_OPEN_READONLY | SQLITE_OPEN_URI, NULL);
    if (result != SQLITE_OK) {
        *error_message = sqlite3_mprintf("%s", database == NULL ? "无法打开 Voxt 数据库" : sqlite3_errmsg(database));
        if (database != NULL) sqlite3_close(database);
        return result;
    }
    sqlite3_busy_timeout(database, 2000);
    int has_bundle = 0;
    (void)sqlite3_exec(database, "PRAGMA table_info(history)", kp_voxt_col_check, &has_bundle, NULL);
    const char *query = has_bundle
        ? "SELECT COALESCE(id, ''), COALESCE(created_at, 0), "
          "COALESCE(app_name, ''), COALESCE(app_bundle, ''), COALESCE(result, ''), "
          "COALESCE(raw_text, ''), COALESCE(audio_ms, 0) "
          "FROM history WHERE COALESCE(status, '') = 'done' ORDER BY created_at ASC"
        : "SELECT COALESCE(id, ''), COALESCE(created_at, 0), "
          "COALESCE(app_name, ''), '', COALESCE(result, ''), "
          "COALESCE(raw_text, ''), COALESCE(audio_ms, 0) "
          "FROM history WHERE COALESCE(status, '') = 'done' ORDER BY created_at ASC";
    char *query_error = NULL;
    result = sqlite3_exec(database, query, kp_voxt_callback, NULL, &query_error);
    if (result != SQLITE_OK) {
        *error_message = query_error == NULL ? sqlite3_mprintf("读取 Voxt 数据库失败") : query_error;
    }
    sqlite3_close(database);
    return result;
}
*/
import "C"

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"time"
	"unsafe"

	"github.com/yhzhu99/KeyPulse/internal/store"
)

var voxtSyncState struct {
	sync.Mutex
	ctx          context.Context
	store        *store.Store
	result       Result
	err          error
	wantBackfill bool
	dayApps      map[string]map[string]store.AppStats
	appAudio     map[string]int64
}

func syncSQLite(ctx context.Context, path string, destination *store.Store) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	databaseURI := url.URL{Scheme: "file", Path: path}
	query := databaseURI.Query()
	query.Set("mode", "ro")
	query.Set("_busy_timeout", "2000")
	databaseURI.RawQuery = query.Encode()
	uri := C.CString(databaseURI.String())
	defer C.free(unsafe.Pointer(uri))

	voxtSyncState.Lock()
	voxtSyncState.ctx = ctx
	voxtSyncState.store = destination
	voxtSyncState.result = Result{}
	voxtSyncState.err = nil
	voxtSyncState.wantBackfill = destination.NeedsVoiceAppBackfill()
	if voxtSyncState.wantBackfill {
		voxtSyncState.dayApps = map[string]map[string]store.AppStats{}
		voxtSyncState.appAudio = map[string]int64{}
	} else {
		voxtSyncState.dayApps = nil
		voxtSyncState.appAudio = nil
	}
	var cError *C.char
	code := C.kp_voxt_sync(uri, &cError)
	result := voxtSyncState.result
	err := voxtSyncState.err
	if code != 0 && err == nil && cError != nil {
		err = errors.New(C.GoString(cError))
	}
	if cError != nil {
		C.sqlite3_free(unsafe.Pointer(cError))
	}
	backfillDays := voxtSyncState.dayApps
	backfillAudio := voxtSyncState.appAudio
	wantBackfill := voxtSyncState.wantBackfill
	voxtSyncState.ctx = nil
	voxtSyncState.store = nil
	voxtSyncState.dayApps = nil
	voxtSyncState.appAudio = nil
	voxtSyncState.wantBackfill = false
	voxtSyncState.Unlock()
	if code != 0 && err == nil {
		err = errors.New("读取 Voxt 数据库失败")
	}
	if err == nil && wantBackfill {
		destination.ApplyVoiceAppBackfill(backfillDays, backfillAudio)
	}
	if err == nil {
		err = destination.Flush()
	}
	return result, err
}

//export kpVoxtRow
func kpVoxtRow(id *C.char, createdAt C.longlong, appName *C.char, appBundle *C.char, resultText *C.char, rawText *C.char, audioMS C.longlong) {
	state := &voxtSyncState
	if state.ctx == nil || state.store == nil {
		return
	}
	if err := state.ctx.Err(); err != nil {
		state.err = err
		return
	}
	rowID := C.GoString(id)
	if rowID == "" {
		return
	}
	text := C.GoString(resultText)
	if text == "" {
		text = C.GoString(rawText)
	}
	counts := store.CountText(text)
	app := normalizeAppName(C.GoString(appName), C.GoString(appBundle))
	at := time.UnixMilli(int64(createdAt))
	alreadySynced := state.wantBackfill && state.store.HasVoxtID(rowID)
	added, err := state.store.AddVoiceCounts(rowID, at, app, counts, int64(audioMS))
	if err != nil {
		state.err = err
		return
	}
	state.result.Rows++
	if alreadySynced {
		date := at.Local().Format("2006-01-02")
		perDay := state.dayApps[date]
		if perDay == nil {
			perDay = map[string]store.AppStats{}
			state.dayApps[date] = perDay
		}
		a := perDay[app]
		a.VoiceZh += counts.ZhChars
		a.VoiceEnWords += counts.EnWords
		a.AudioMS += int64(audioMS)
		perDay[app] = a
		state.appAudio[app] += int64(audioMS)
	}
	if added {
		state.result.Added++
		state.result.Characters += counts.ZhChars + counts.EnWords
		state.result.AudioMS += int64(audioMS)
	}
}
