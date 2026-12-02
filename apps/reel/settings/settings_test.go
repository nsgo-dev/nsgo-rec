package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestRoundTrip(t *testing.T) {
	s := Defaults()
	s.HotKey = "ctrl+alt+r"
	s.Countdown = 0
	s.Format = FormatGIF
	s.FPS = 30
	s.GIFFPS = 24
	s.GIFScale = 25
	s.ShowCursor = false
	s.ShowClicks = true
	s.Codec = recorder.CodecHEVC
	s.ZoomMarkKey = "mod+alt+m"
	s.AutoZoom = false
	s.ZoomScale = 200
	s.SaveDir = "/Users/me/Desktop"
	s.SaveDirToken = "token"
	s.LastRegion = &SavedRegion{DisplayID: "2", Rect: geom.Rect{X: -10, Y: 20, W: 300, H: 200}}
	s.Recent = []string{"/a.mp4", "/b.gif"}
	data, err := Encode(s)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(s) || !reflect.DeepEqual(got, s) {
		t.Fatalf("round trip = %+v, want %+v", got, s)
	}
}

func TestMissingFieldsKeepDefaults(t *testing.T) {
	got, err := Decode([]byte(`{"countdown":0,"showCursor":false}`))
	if err != nil {
		t.Fatal(err)
	}
	want := Defaults()
	want.Countdown = 0
	want.ShowCursor = false
	if !got.Equal(want) {
		t.Fatalf("Decode = %+v, want %+v", got, want)
	}
	got, err = Decode([]byte(`{}`))
	if err != nil || !got.Equal(Defaults()) {
		t.Fatalf("empty document = %+v, %v", got, err)
	}
}

func TestDecodeNormalizes(t *testing.T) {
	got, err := Decode([]byte(`{"countdown":7,"format":"webm","fps":120,"gifFPS":60,"gifScale":33,"codec":"av1","zoomScale":300,"lastRegion":{"displayID":"1","rect":{"x":0,"y":0,"w":0,"h":10}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(Defaults()) {
		t.Fatalf("Decode = %+v, want the defaults", got)
	}
}

func TestDecodeMalformed(t *testing.T) {
	got, err := Decode([]byte(`{"countdown":`))
	if err == nil || !got.Equal(Defaults()) {
		t.Fatalf("Decode = %+v, %v", got, err)
	}
}

// One field of the wrong type keeps its default; the fields that parsed keep their values, and the error says which field was wrong.
func TestDecodeKeepsFieldsBesideAWrongType(t *testing.T) {
	got, err := Decode([]byte(`{"hotKey":"mod+shift+6","countdown":"five","fps":30,"format":"gif","codec":"hevc","recent":["/a.mp4"],"onboardingDone":true}`))
	var typeErr *json.UnmarshalTypeError
	if !errors.As(err, &typeErr) || typeErr.Field != "countdown" {
		t.Fatalf("Decode error = %v, want a type error on countdown", err)
	}
	want := Defaults()
	want.HotKey, want.FPS, want.Format, want.Codec, want.Recent, want.OnboardingDone = "mod+shift+6", 30, FormatGIF, recorder.CodecHEVC, []string{"/a.mp4"}, true
	if !got.Equal(want) {
		t.Fatalf("Decode = %+v, want %+v", got, want)
	}
	// What parsed is normalized too.
	got, err = Decode([]byte(`{"countdown":"five","fps":120}`))
	if err == nil || got.FPS != Defaults().FPS {
		t.Fatalf("Decode = %+v, %v, want the default frame rate and an error", got, err)
	}
	// A wrong-typed entry of Recent is dropped, not kept as an empty path.
	got, err = Decode([]byte(`{"recent":["/a.mp4",5,"/b.mp4"]}`))
	if err == nil || !slices.Equal(got.Recent, []string{"/a.mp4", "/b.mp4"}) {
		t.Fatalf("Decode Recent = %q, %v, want the two paths and an error", got.Recent, err)
	}
}

func TestAddRecent(t *testing.T) {
	s := Defaults()
	for i := range MaxRecent + 3 {
		s = s.AddRecent(fmt.Sprintf("/r%d.mp4", i))
	}
	if len(s.Recent) != MaxRecent || s.Recent[0] != "/r12.mp4" || s.Recent[MaxRecent-1] != "/r3.mp4" {
		t.Fatalf("Recent = %v", s.Recent)
	}
	before := s.Recent
	s2 := s.AddRecent("/r5.mp4")
	if s2.Recent[0] != "/r5.mp4" || len(s2.Recent) != MaxRecent || before[0] != "/r12.mp4" {
		t.Fatalf("moving an entry to the front = %v, original %v", s2.Recent, before)
	}
	for i, p := range s2.Recent[1:] {
		if p == "/r5.mp4" {
			t.Fatalf("duplicate at %d: %v", i+1, s2.Recent)
		}
	}
}

// TestEqualCoversEveryField fails when a field is added to Settings without being compared by Equal.
func TestEqualCoversEveryField(t *testing.T) {
	base := Defaults()
	v := reflect.ValueOf(&base).Elem()
	for i := range v.NumField() {
		changed := Defaults()
		f := reflect.ValueOf(&changed).Elem().Field(i)
		switch f.Kind() {
		case reflect.String:
			f.SetString(f.String() + "x")
		case reflect.Int:
			f.SetInt(f.Int() + 1)
		case reflect.Bool:
			f.SetBool(!f.Bool())
		case reflect.Pointer:
			f.Set(reflect.ValueOf(&SavedRegion{DisplayID: "1", Rect: geom.Rect{W: 1, H: 1}}))
		case reflect.Slice:
			f.Set(reflect.ValueOf([]string{"x"}))
		default:
			t.Fatalf("field %s has kind %s, which this test does not change", v.Type().Field(i).Name, f.Kind())
		}
		if changed.Equal(base) {
			t.Errorf("Equal ignores %s", v.Type().Field(i).Name)
		}
	}
}

func TestToggleCountdownRestoresItsSeconds(t *testing.T) {
	s := Defaults()
	s.Countdown = 5
	off := s.ToggleCountdown()
	if off.Countdown != 0 || off.LastCountdown != 5 {
		t.Fatalf("off = %d, last %d", off.Countdown, off.LastCountdown)
	}
	if on := off.ToggleCountdown(); on.Countdown != 5 {
		t.Fatalf("on again = %d, want 5", on.Countdown)
	}
	s.Countdown, s.LastCountdown = 0, 0
	if on := s.ToggleCountdown(); on.Countdown != 3 {
		t.Fatalf("on with nothing remembered = %d, want 3", on.Countdown)
	}
	if got := (Settings{LastCountdown: 7}).Normalize().LastCountdown; got != 0 {
		t.Fatalf("Normalize kept LastCountdown %d", got)
	}
}

func TestOptions(t *testing.T) {
	o := Defaults().Options("/tmp/x.mp4")
	if o.FPS != 60 || o.Codec != recorder.CodecH264 || !o.ShowCursor || o.ShowClicks || o.OutPath != "/tmp/x.mp4" {
		t.Fatalf("Options = %+v", o)
	}
}

func TestLoadSaveStorage(t *testing.T) {
	var cx *core.Scope
	app := nsgotest.Start(t, func(s *core.Scope) core.Node { cx = s; return core.View{} },
		nsgotest.Storage(map[string]string{Key: `{"countdown":5}`}))
	var got Settings
	app.Post(func() { got = Load(cx) })
	app.Settle()
	if got.Countdown != 5 || got.FPS != 60 {
		t.Fatalf("Load = %+v", got)
	}
	got.Format = FormatGIF
	var err error
	app.Post(func() { err = Save(cx, got) })
	app.Settle()
	if err != nil {
		t.Fatal(err)
	}
	stored, ok := app.Storage().GetItem(Key)
	if !ok {
		t.Fatal("Save stored nothing")
	}
	back, err := Decode([]byte(stored))
	if err != nil || !back.Equal(got) {
		t.Fatalf("stored %s, decoded %+v, %v", stored, back, err)
	}
}

func TestLoadDefaultsWithoutStorage(t *testing.T) {
	var cx *core.Scope
	app := nsgotest.Start(t, func(s *core.Scope) core.Node { cx = s; return core.View{} })
	var got Settings
	app.Post(func() { got = Load(cx) })
	app.Settle()
	if !got.Equal(Defaults()) {
		t.Fatalf("Load = %+v", got)
	}
}

func TestAspectAndModeNormalize(t *testing.T) {
	for _, a := range Aspects {
		s := Defaults()
		s.Aspect = a.Name
		if got := s.Normalize().Aspect; got != a.Name {
			t.Errorf("Normalize changed aspect %q to %q", a.Name, got)
		}
	}
	s := Defaults()
	s.Aspect, s.Mode = "21:9", recorder.TargetKind(7)
	if got := s.Normalize(); got.Aspect != "" || got.Mode != recorder.TargetRegion {
		t.Fatalf("Normalize = aspect %q mode %v, want free and region", got.Aspect, got.Mode)
	}
	s.Mode = recorder.TargetWindow
	if got := s.Normalize().Mode; got != recorder.TargetWindow {
		t.Fatalf("Normalize changed the window mode to %v", got)
	}
	if d := Defaults(); d.Mode != recorder.TargetRegion || d.Aspect != "" || d.OnboardingDone || d.HotKey != "alt+shift+r" {
		t.Fatalf("Defaults = %+v", d)
	}
}

func TestOnboardingMigration(t *testing.T) {
	load := func(stored map[string]string) Settings {
		t.Helper()
		var cx *core.Scope
		opts := []nsgotest.Option{}
		if stored != nil {
			opts = append(opts, nsgotest.Storage(stored))
		}
		app := nsgotest.Start(t, func(s *core.Scope) core.Node { cx = s; return core.View{} }, opts...)
		var got Settings
		app.Post(func() { got = Load(cx) })
		app.Settle()
		return got
	}
	// Settings an earlier version stored lack the key: their user has used Reel, so onboarding is skipped, and their shortcut is kept.
	if got := load(map[string]string{Key: `{"hotKey":"mod+shift+6","countdown":5}`}); !got.OnboardingDone || got.HotKey != "mod+shift+6" {
		t.Fatalf("old settings = %+v, want onboarding done and the old shortcut", got)
	}
	if got := load(map[string]string{Key: `{"onboardingDone":false}`}); got.OnboardingDone {
		t.Fatal("stored onboardingDone false came back true")
	}
	if got := load(nil); got.OnboardingDone {
		t.Fatal("a new install skips onboarding")
	}
	// A field of the wrong type neither resets the other settings nor replays onboarding.
	if got := load(map[string]string{Key: `{"hotKey":"mod+shift+6","fps":"sixty","onboardingDone":true}`}); !got.OnboardingDone || got.HotKey != "mod+shift+6" || got.FPS != Defaults().FPS {
		t.Fatalf("settings with a wrong type = %+v, want onboarding done, the shortcut kept and the default frame rate", got)
	}
	if got := load(map[string]string{Key: `{"hotKey":"mod+shift+6","countdown":[]}`}); !got.OnboardingDone || got.HotKey != "mod+shift+6" {
		t.Fatalf("old settings with a wrong type = %+v, want onboarding done and the shortcut kept", got)
	}
	// Even onboardingDone of the wrong type is from a user who has used Reel.
	if got := load(map[string]string{Key: `{"onboardingDone":"yes"}`}); !got.OnboardingDone {
		t.Fatal("onboardingDone of the wrong type replays onboarding")
	}
	// What is not a JSON object is not settings: the defaults, onboarding included.
	for _, stored := range []string{`{"countdown":`, `null`, `[1]`, `"x"`} {
		if got := load(map[string]string{Key: stored}); !got.Equal(Defaults()) {
			t.Errorf("stored %s = %+v, want the defaults", stored, got)
		}
	}
}

// The default hot key is one string on every platform, which NSGo maps to Option-Shift-R on macOS and Alt+Shift+R on Windows and Linux; a platform must not get a different default.
func TestDefaultHotKeyOnEveryPlatform(t *testing.T) {
	if got := Defaults().HotKey; got != "alt+shift+r" {
		t.Errorf("default hot key on %s = %q, want alt+shift+r", runtime.GOOS, got)
	}
}

func TestZoomMarkKey(t *testing.T) {
	if got := Defaults().ZoomMarkKey; got != "alt+shift+z" {
		t.Fatalf("default zoom-marker shortcut = %q", got)
	}
	old, err := Decode([]byte(`{"hotKey":"alt+shift+r"}`))
	if err != nil || old.ZoomMarkKey != Defaults().ZoomMarkKey {
		t.Fatalf("settings stored before the zoom marker decode to %q, %v; want the default", old.ZoomMarkKey, err)
	}
	cleared, err := Decode([]byte(`{"zoomMarkKey":""}`))
	if err != nil || cleared.ZoomMarkKey != "" {
		t.Fatalf("a cleared zoom-marker shortcut decodes to %q, %v", cleared.ZoomMarkKey, err)
	}
}

func TestZoomDefaults(t *testing.T) {
	d := Defaults()
	if !d.AutoZoom || d.ZoomScale != 150 {
		t.Fatalf("Defaults zoom = auto %v scale %d, want on at 150", d.AutoZoom, d.ZoomScale)
	}
	// Settings stored before auto-zoom existed get it on, as a new install does.
	old, err := Decode([]byte(`{"hotKey":"alt+shift+r"}`))
	if err != nil || !old.AutoZoom || old.ZoomScale != 150 {
		t.Fatalf("settings stored before auto-zoom = auto %v scale %d, %v", old.AutoZoom, old.ZoomScale, err)
	}
	off, err := Decode([]byte(`{"autoZoom":false,"zoomScale":125}`))
	if err != nil || off.AutoZoom || off.ZoomScale != 125 {
		t.Fatalf("stored zoom settings = auto %v scale %d, %v", off.AutoZoom, off.ZoomScale, err)
	}
	for _, v := range ZoomScales {
		s := d
		s.ZoomScale = v
		if got := s.Normalize().ZoomScale; got != v {
			t.Errorf("Normalize changed zoom scale %d to %d", v, got)
		}
	}
}

func TestNormalizeKeepsOnlyReelsLanguages(t *testing.T) {
	for _, l := range Languages {
		s := Defaults()
		s.Language = l.Tag
		if got := s.Normalize().Language; got != l.Tag {
			t.Errorf("Normalize changed language %q to %q", l.Tag, got)
		}
	}
	s := Defaults()
	s.Language = "xx"
	if got := s.Normalize().Language; got != "" {
		t.Errorf("Normalize kept language %q", got)
	}
	if len(Languages) != 16 {
		t.Errorf("%d languages, want the website's 16", len(Languages))
	}
}
