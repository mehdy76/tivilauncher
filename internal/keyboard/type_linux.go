package keyboard

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
	"unicode"

	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/x11"
)

const (
	capsLockCode = 58 + 8
	shiftCode    = 42 + 8

	// A program looks at the keymap when it handles the key, not when it is pressed. So
	// the new one must be known before, and stay for a while after.
	keymapBefore = 30 * time.Millisecond
	keymapAfter  = 250 * time.Millisecond

	// spareLimit bounds how many keys are lent at once.
	spareLimit = 24
)

// typing keeps two texts from sharing the spare keys.
var typing sync.Mutex

// stroke is how to type a character: a key, maybe with Shift.
type stroke struct {
	code  xproto.Keycode
	shift bool
}

// Type writes text into the foreground window. The characters that the keyboard layout
// lacks are lent, for a moment, a key that has none.
func Type(text string) error {
	for _, r := range text {
		if r < ' ' || r == 0x7F {
			return errors.New("control characters cannot be typed")
		}
	}
	if text == "" {
		return nil
	}
	c, err := open()
	if err != nil {
		return err
	}
	typing.Lock()
	defer typing.Unlock()

	pointer, err := xproto.QueryPointer(c.Conn, c.Root).Reply()
	if err != nil {
		return fmt.Errorf("XQueryPointer: %w", err)
	}
	if pointer.Mask&xproto.ModMaskLock != 0 { // it would change the case
		if err := tap(c, stroke{code: capsLockCode}); err != nil {
			return err
		}
		defer func() { _ = tap(c, stroke{code: capsLockCode}) }()
	}
	layout, err := readLayout(c)
	if err != nil {
		return err
	}
	// The layout in use is among several: the core protocol gives the keys of the first.
	known := layout.strokes
	if pointer.Mask>>13&3 != 0 {
		known = nil
	}
	spare := layout.spare[:min(len(layout.spare), spareLimit)]
	for _, part := range split([]rune(text), known, len(spare)) {
		if err := typePart(c, part, known, spare, layout.width); err != nil {
			return err
		}
	}
	return nil
}

// split cuts a text where it would need more spare keys than there are.
func split(text []rune, known map[rune]stroke, spares int) (parts [][]rune) {
	start, lent := 0, make(map[rune]bool)
	for i, r := range text {
		if _, found := known[r]; found || lent[r] {
			continue
		}
		if len(lent) == spares && i > start {
			parts, start = append(parts, text[start:i]), i
			clear(lent)
		}
		lent[r] = true
	}
	return append(parts, text[start:])
}

func typePart(c *x11.Conn, text []rune, known map[rune]stroke, spare []xproto.Keycode, width byte) error {
	lent := make(map[rune]xproto.Keycode)
	for _, r := range text {
		if _, found := known[r]; found || lent[r] != 0 {
			continue
		}
		if len(lent) == len(spare) {
			return errors.New("the keyboard has no spare key to type this character with")
		}
		lent[r] = spare[len(lent)]
	}
	if len(lent) > 0 {
		defer func() {
			time.Sleep(keymapAfter)
			for _, code := range lent {
				_ = setKey(c, code, width, 0)
			}
		}()
		for r, code := range lent {
			if err := setKey(c, code, width, keysym(r)); err != nil {
				return err
			}
		}
		time.Sleep(keymapBefore)
	}
	for _, r := range text {
		s, found := known[r]
		if !found {
			s = stroke{code: lent[r]}
		}
		if err := tap(c, s); err != nil {
			return err
		}
	}
	return nil
}

func tap(c *x11.Conn, s stroke) (err error) {
	if s.shift {
		if err := press(c, shiftCode, true); err != nil {
			return err
		}
		defer func() { err = errors.Join(err, press(c, shiftCode, false)) }()
	}
	if err := press(c, s.code, true); err != nil {
		return err
	}
	return press(c, s.code, false)
}

// setKey gives a key the same character with and without Shift, or none.
func setKey(c *x11.Conn, code xproto.Keycode, width byte, sym xproto.Keysym) error {
	syms := slices.Repeat([]xproto.Keysym{0}, int(width))
	syms[0] = sym
	if width > 1 {
		syms[1] = sym
	}
	if err := xproto.ChangeKeyboardMappingChecked(c.Conn, 1, code, width, syms).Check(); err != nil {
		return fmt.Errorf("XChangeKeyboardMapping: %w", err)
	}
	return nil
}

// keysym is the number that X gives to a character.
func keysym(r rune) xproto.Keysym {
	if r <= unicode.MaxLatin1 {
		return xproto.Keysym(r)
	}
	return xproto.Keysym(0x01000000 | r)
}

type layout struct {
	strokes map[rune]stroke
	spare   []xproto.Keycode // keys without any character
	width   byte             // how many characters a key may have
}

func readLayout(c *x11.Conn) (layout, error) {
	setup := xproto.Setup(c.Conn)
	reply, err := xproto.GetKeyboardMapping(c.Conn, setup.MinKeycode, byte(setup.MaxKeycode-setup.MinKeycode+1)).Reply()
	if err != nil {
		return layout{}, fmt.Errorf("XGetKeyboardMapping: %w", err)
	}
	return newLayout(setup.MinKeycode, reply.KeysymsPerKeycode, reply.Keysyms), nil
}

func newLayout(first xproto.Keycode, width byte, syms []xproto.Keysym) layout {
	l := layout{strokes: make(map[rune]stroke), width: width}
	add := func(sym xproto.Keysym, s stroke) {
		r := rune(sym)
		if sym >= 0x01000100 && sym <= 0x0110FFFF {
			r = rune(sym &^ 0x01000000)
		} else if sym < ' ' || sym > unicode.MaxLatin1 || sym >= 0x7F && sym < 0xA0 {
			return // not a character, or one of the former numbers
		}
		if old, found := l.strokes[r]; !found || old.shift && !s.shift {
			l.strokes[r] = s
		}
	}
	for i := 0; i+int(width) <= len(syms); i += int(width) {
		code, key := first+xproto.Keycode(i/int(width)), syms[i:i+int(width)]
		if !slices.ContainsFunc(key, func(s xproto.Keysym) bool { return s != 0 }) {
			l.spare = append(l.spare, code)
			continue
		}
		add(key[0], stroke{code: code})
		if width > 1 {
			if key[1] == 0 && key[0] < unicode.MaxLatin1 && unicode.IsLower(rune(key[0])) {
				// X leaves out the capital of a letter that has nothing else.
				add(xproto.Keysym(unicode.ToUpper(rune(key[0]))), stroke{code: code, shift: true})
				continue
			}
			add(key[1], stroke{code: code, shift: true})
		}
	}
	slices.Reverse(l.spare) // the highest are the least used
	return l
}
