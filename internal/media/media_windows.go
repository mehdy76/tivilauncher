// Package media pauses whatever is playing on the PC, through the media
// sessions that applications register with Windows.
package media

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"
	"unsafe"
)

const (
	pollInterval = 2 * time.Millisecond
	// settleTime is how long a worker outlives its cancelled caller, to let
	// pending operations finish before their apartment goes away.
	settleTime = 2 * time.Second
)

// busy admits one worker at a time, so that a hung media application cannot
// pile up blocked threads.
var busy = make(chan struct{}, 1)

// PausePlaying pauses every media session that is currently playing and returns
// how many accepted. It never starts playback. A session that fails or refuses
// is reported in the error, and the others are still paused.
//
// Accepted means that Windows delivered the request: an application that
// ignores it is counted too, and is still playing afterwards.
//
// An application that never answers holds the call until ctx ends, so give ctx
// a deadline. When ctx ends first the count is 0, although pauses already
// requested may still take effect.
func PausePlaying(ctx context.Context) (int, error) {
	return run(ctx, pausePlaying)
}

// Pause does the same for the program exe only. It returns 0 without an error
// when the program plays nothing.
func Pause(ctx context.Context, exe string) (int, error) {
	return run(ctx, func(caller, settle context.Context) (int, error) {
		return request(caller, settle, pause, belongsTo(exe))
	})
}

// Resume starts again what the program exe has paused.
func Resume(ctx context.Context, exe string) (int, error) {
	return run(ctx, func(caller, settle context.Context) (int, error) {
		return request(caller, settle, resume, belongsTo(exe))
	})
}

// Skip goes to the next thing that the program exe plays, or to the previous one.
// It returns 0 when the program plays nothing or has nothing else to play.
func Skip(ctx context.Context, exe string, forward bool) (int, error) {
	what := previous
	if forward {
		what = next
	}
	return run(ctx, func(caller, settle context.Context) (int, error) {
		return request(caller, settle, what, belongsTo(exe))
	})
}

func belongsTo(exe string) func(appID string) bool {
	return func(appID string) bool { return matches(appID, exe) }
}

// run executes work on a COM thread and returns as soon as ctx ends, even if a
// COM call is stuck: the worker owns every reference and releases them itself.
func run(ctx context.Context, work func(caller, settle context.Context) (int, error)) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if err := loadCombase(); err != nil {
		return 0, err
	}
	select {
	case busy <- struct{}{}:
	case <-ctx.Done():
		return 0, ctx.Err()
	}

	type result struct {
		count int
		err   error
	}
	done := make(chan result, 1) // buffered: the caller may have left
	go func() {
		defer func() { <-busy }()
		settle, stop := context.WithCancel(context.WithoutCancel(ctx))
		defer stop()
		defer context.AfterFunc(ctx, func() { time.AfterFunc(settleTime, stop) })()

		var r result
		r.err = inApartment(func() (err error) {
			r.count, err = work(ctx, settle)
			return err
		})
		done <- r
	}()
	select {
	case r := <-done:
		return r.count, r.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

// inApartment runs f on a thread of the multithreaded apartment, which needs
// no message loop for asynchronous operations to complete.
func inApartment(f func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, _, _ := procRoInitialize.Call(roInitMultithreaded)
	if err := checkHRESULT("RoInitialize", r); err != nil {
		return err // a failed call must not be balanced
	}
	// S_FALSE (already initialised) counts as a reference too.
	defer func() { _, _, _ = procRoUninitialize.Call() }()
	return f()
}

// playingOrPaused is any session that has something to play.
const playingOrPaused int32 = -1

// order is something to ask to the sessions that have a given status.
type order struct {
	verb   string // for messages
	method string
	slot   int
	status int32
}

var (
	pause    = order{"pause", "TryPauseAsync", slotSessionTryPause, statusPlaying}
	resume   = order{"resume", "TryPlayAsync", slotSessionTryPlay, statusPaused}
	next     = order{"skip", "TrySkipNextAsync", slotSessionTryNext, playingOrPaused}
	previous = order{"go back", "TrySkipPreviousAsync", slotSessionTryPrevious, playingOrPaused}
)

func pausePlaying(caller, settle context.Context) (int, error) {
	return request(caller, settle, pause, func(string) bool { return true })
}

// request gives an order to the sessions of the wanted applications.
func request(caller, settle context.Context, what order, wanted func(appID string) bool) (int, error) {
	type request struct {
		appID     string
		operation *object
	}
	var requests []request
	defer func() {
		for _, r := range requests {
			r.operation.release()
		}
	}()

	// Ask every session before waiting for any, so a slow one delays nobody.
	err := eachSession(settle, what.status, func(session *object) error {
		if err := caller.Err(); err != nil {
			return err
		}
		appID, err := session.getString("get_SourceAppUserModelId", slotSessionAppID)
		if err != nil {
			appID = "unknown application"
		}
		if !wanted(appID) {
			return nil
		}
		operation, err := session.getObject(what.method, what.slot)
		if err != nil {
			return fmt.Errorf("%s %s: %w", what.verb, appID, err)
		}
		requests = append(requests, request{appID, operation})
		return nil
	})

	errs := []error{err}
	done := 0
	for _, r := range requests {
		var accepted bool
		if err := await(settle, what.method, r.operation, unsafe.Pointer(&accepted)); err != nil {
			errs = append(errs, fmt.Errorf("%s %s: %w", what.verb, r.appID, err))
		} else if !accepted {
			errs = append(errs, fmt.Errorf("%s %s: the application refused", what.verb, r.appID))
		} else {
			done++
		}
	}
	return done, errors.Join(errs...)
}

func eachPlaying(ctx context.Context, f func(session *object) error) error {
	return eachSession(ctx, statusPlaying, f)
}

// eachSession calls f for each session that has the given status. The session is
// only valid during the call. Errors are collected and do not stop the walk.
func eachSession(ctx context.Context, status int32, f func(session *object) error) error {
	statics, err := activationFactory(managerClass, &iidManagerStatics)
	if err != nil {
		return err
	}
	defer statics.release()
	operation, err := statics.getObject("RequestAsync", slotStaticsRequestAsync)
	if err != nil {
		return err
	}
	defer operation.release()
	var manager *object
	if err := await(ctx, "RequestAsync", operation, unsafe.Pointer(&manager)); err != nil {
		return err
	}
	if manager == nil {
		return errors.New("RequestAsync returned no session manager")
	}
	defer manager.release()
	sessions, err := manager.getObject("GetSessions", slotManagerGetSessions)
	if err != nil {
		return err
	}
	defer sessions.release()
	var size uint32
	if err := sessions.get("IVectorView.get_Size", slotVectorSize, unsafe.Pointer(&size)); err != nil {
		return err
	}
	var errs []error
	for i := range size {
		errs = append(errs, visit(sessions, i, status, f))
	}
	return errors.Join(errs...)
}

func visit(sessions *object, index uint32, wanted int32, f func(session *object) error) error {
	session, err := sessions.at(index)
	if err != nil {
		return err
	}
	defer session.release()
	info, err := session.getObject("GetPlaybackInfo", slotSessionPlaybackInfo)
	if err != nil {
		return err
	}
	defer info.release()
	var status int32
	if err := info.get("get_PlaybackStatus", slotPlaybackInfoStatus, unsafe.Pointer(&status)); err != nil {
		return err
	}
	if status != wanted && !(wanted == playingOrPaused && (status == statusPlaying || status == statusPaused)) {
		return nil
	}
	return f(session)
}

// await polls an IAsyncOperation, which spares implementing a COM callback in
// Go, then stores its result in out. The caller keeps ownership of operation:
// releasing it while it is still running is safe, it holds its own references.
func await(ctx context.Context, name string, operation *object, out unsafe.Pointer) error {
	info, err := operation.queryInterface(&iidAsyncInfo)
	if err != nil {
		return err
	}
	defer info.release()
	for {
		var status int32
		if err := info.get("IAsyncInfo.get_Status", slotAsyncInfoStatus, unsafe.Pointer(&status)); err != nil {
			return err
		}
		switch status {
		case asyncCompleted:
			return operation.get(name, slotOperationGetResults, out)
		case asyncCanceled:
			return fmt.Errorf("%s was cancelled by Windows", name)
		case asyncStarted:
			if err := ctx.Err(); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			time.Sleep(pollInterval)
		default:
			var code int32
			if err := info.get("IAsyncInfo.get_ErrorCode", slotAsyncInfoErrorCode, unsafe.Pointer(&code)); err != nil {
				return err
			}
			if err := checkHRESULT(name, uintptr(uint32(code))); err != nil {
				return err
			}
			return fmt.Errorf("%s failed with status %d", name, status)
		}
	}
}

// Playing returns how many sessions are playing.
func Playing(ctx context.Context) (int, error) {
	return run(ctx, func(_, settle context.Context) (count int, err error) {
		err = eachPlaying(settle, func(*object) error {
			count++
			return nil
		})
		return count, err
	})
}
