package remote

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

type fixtureButton struct {
	Name     string `json:"name"`
	Press    string `json:"press"`
	Release  string `json:"release"`
	WrongKey *struct {
		Name string `json:"name"`
		VK   Key    `json:"vk"`
	} `json:"wrong_key"`

	button Button
}

type fixture struct {
	Handle  uint16          `json:"handle"`
	Buttons []fixtureButton `json:"buttons"`
}

func loadFixture(t testing.TB) fixture {
	t.Helper()
	data, err := os.ReadFile("../../testdata/xiaomi-32b2.json")
	if err != nil {
		t.Fatal(err)
	}
	var f fixture
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	byName := map[string]Button{}
	for _, b := range AllButtons() {
		byName[b.String()] = b
	}
	for i := range f.Buttons {
		b, ok := byName[f.Buttons[i].Name]
		if !ok {
			t.Fatalf("unknown button %q in fixture", f.Buttons[i].Name)
		}
		f.Buttons[i].button = b
	}
	if len(f.Buttons) != 11 || len(byName) != 11 {
		t.Fatalf("got %d fixture buttons and %d buttons, want 11", len(f.Buttons), len(byName))
	}
	return f
}

// frame rebuilds the L2CAP/ATT header around a captured report.
func frame(t testing.TB, handle uint16, report string) []byte {
	t.Helper()
	value, err := hex.DecodeString(report)
	if err != nil {
		t.Fatal(err)
	}
	header := []byte{0x0B, 0x00, 0x04, 0x00, 0x1B, byte(handle), byte(handle >> 8)}
	return append(header, value...)
}
