// Package media pauses whatever is playing on the PC, through the media
// sessions that applications register with Windows.
package media

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/winrt"
)

// Interface IDs, method order and enum values were read on Windows 11 build
// 26300 from C:\Windows\System32\WinMetadata\Windows.Media.winmd, as in internal/winrt.
var iidManagerStatics = windows.GUID{Data1: 0x2050c4ee, Data2: 0x11a0, Data3: 0x57de, Data4: [8]byte{0xae, 0xd7, 0xc9, 0x7c, 0x70, 0x33, 0x82, 0x45}}

const managerClass = "Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager"

// Vtable slots.
const (
	slotStaticsRequestAsync = 6 // IGlobalSystemMediaTransportControlsSessionManagerStatics
	slotManagerGetSessions  = 7 // IGlobalSystemMediaTransportControlsSessionManager

	slotSessionAppID        = 6 // IGlobalSystemMediaTransportControlsSession
	slotSessionPlaybackInfo = 9
	slotSessionTryPlay      = 10
	slotSessionTryPause     = 11
	slotSessionTryNext      = 16
	slotSessionTryPrevious  = 17

	slotPlaybackInfoStatus = 7 // IGlobalSystemMediaTransportControlsSessionPlaybackInfo

	slotVectorSize = 7 // IVectorView<T>
)

// GlobalSystemMediaTransportControlsSessionPlaybackStatus.
const (
	statusPlaying int32 = 4
	statusPaused  int32 = 5
)

const (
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
	if err := winrt.Load(); err != nil {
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
		r.err = winrt.InApartment(func() (err error) {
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
		operation *winrt.Object
	}
	var requests []request
	defer func() {
		for _, r := range requests {
			r.operation.Release()
		}
	}()

	// Ask every session before waiting for any, so a slow one delays nobody.
	err := eachSession(settle, what.status, func(session *winrt.Object) error {
		if err := caller.Err(); err != nil {
			return err
		}
		appID, err := session.GetString("get_SourceAppUserModelId", slotSessionAppID)
		if err != nil {
			appID = "unknown application"
		}
		if !wanted(appID) {
			return nil
		}
		operation, err := session.GetObject(what.method, what.slot)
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
		if err := winrt.Await(settle, what.method, r.operation, unsafe.Pointer(&accepted)); err != nil {
			errs = append(errs, fmt.Errorf("%s %s: %w", what.verb, r.appID, err))
		} else if !accepted {
			errs = append(errs, fmt.Errorf("%s %s: the application refused", what.verb, r.appID))
		} else {
			done++
		}
	}
	return done, errors.Join(errs...)
}

func eachPlaying(ctx context.Context, f func(session *winrt.Object) error) error {
	return eachSession(ctx, statusPlaying, f)
}

// eachSession calls f for each session that has the given status. The session is
// only valid during the call. Errors are collected and do not stop the walk.
func eachSession(ctx context.Context, status int32, f func(session *winrt.Object) error) error {
	statics, err := winrt.Factory(managerClass, &iidManagerStatics)
	if err != nil {
		return err
	}
	defer statics.Release()
	operation, err := statics.GetObject("RequestAsync", slotStaticsRequestAsync)
	if err != nil {
		return err
	}
	defer operation.Release()
	var manager *winrt.Object
	if err := winrt.Await(ctx, "RequestAsync", operation, unsafe.Pointer(&manager)); err != nil {
		return err
	}
	if manager == nil {
		return errors.New("RequestAsync returned no session manager")
	}
	defer manager.Release()
	sessions, err := manager.GetObject("GetSessions", slotManagerGetSessions)
	if err != nil {
		return err
	}
	defer sessions.Release()
	var size uint32
	if err := sessions.Get("IVectorView.get_Size", slotVectorSize, unsafe.Pointer(&size)); err != nil {
		return err
	}
	var errs []error
	for i := range size {
		errs = append(errs, visit(sessions, i, status, f))
	}
	return errors.Join(errs...)
}

func visit(sessions *winrt.Object, index uint32, wanted int32, f func(session *winrt.Object) error) error {
	session, err := sessions.At(index)
	if err != nil {
		return err
	}
	defer session.Release()
	info, err := session.GetObject("GetPlaybackInfo", slotSessionPlaybackInfo)
	if err != nil {
		return err
	}
	defer info.Release()
	var status int32
	if err := info.Get("get_PlaybackStatus", slotPlaybackInfoStatus, unsafe.Pointer(&status)); err != nil {
		return err
	}
	if status != wanted && (wanted != playingOrPaused || status != statusPlaying && status != statusPaused) {
		return nil
	}
	return f(session)
}

// Playing returns how many sessions are playing.
func Playing(ctx context.Context) (int, error) {
	return run(ctx, func(_, settle context.Context) (count int, err error) {
		err = eachPlaying(settle, func(*winrt.Object) error {
			count++
			return nil
		})
		return count, err
	})
}
