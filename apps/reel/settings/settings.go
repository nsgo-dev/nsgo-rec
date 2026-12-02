// Package settings holds Reel's preferences and keeps them as one JSON document under one key of the app's storage.
package settings

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/nsgo-dev/nsgo-reel/apps/reel/geom"
	"github.com/nsgo-dev/nsgo-reel/apps/reel/recorder"
	"github.com/nsgo-dev/nsgo/core"
)

// Key is the storage key the settings live under.
const Key = "settings.v1"

// MaxRecent is how many saved recordings Recent keeps.
const MaxRecent = 10

// Format is the file format a recording is saved as.
type Format string

const (
	// FormatMP4 saves the recording's MP4, trimmed without re-encoding.
	FormatMP4 Format = "mp4"
	// FormatGIF converts the recording to an animated GIF.
	FormatGIF Format = "gif"
)

// Ext returns the format's file extension with its dot.
func (f Format) Ext() string { return "." + string(f) }

// The values the choices offer; Normalize replaces anything else with the default.
var (
	Countdowns = []int{0, 3, 5}
	FPSChoices = []int{30, 60}
	GIFFPSs    = []int{10, 15, 24}
	GIFScales  = []int{100, 75, 50, 25}
	// ZoomScales are the zoom factors of a zoom segment, in percent.
	ZoomScales = []int{125, 150, 200}
)

// Aspect is a region's aspect ratio the quick panel offers: Name is what Settings.Aspect stores, W:H the ratio, 0:0 for a free region.
type Aspect struct {
	Name string
	W, H int
}

// Aspects are the region's aspect ratios, free first; Normalize replaces any other Settings.Aspect with "".
var Aspects = []Aspect{{Name: ""}, {Name: "16:9", W: 16, H: 9}, {Name: "9:16", W: 9, H: 16}, {Name: "1:1", W: 1, H: 1}, {Name: "4:3", W: 4, H: 3}}

// Language is a language Reel is translated to: Tag is its BCP 47 tag, as Settings.Language stores it and core.Scope.SetLocale takes it, and Name its own name (an endonym), which the language picker shows in every language.
type Language struct {
	Tag, Name string
}

// Languages are the languages Reel is translated to, the website's, in its menu order; each has a catalog in locales/.
var Languages = []Language{
	{Tag: "en", Name: "English"},
	{Tag: "zh-Hans", Name: "简体中文"},
	{Tag: "zh-Hant", Name: "繁體中文"},
	{Tag: "ja", Name: "日本語"},
	{Tag: "ko", Name: "한국어"},
	{Tag: "es", Name: "Español"},
	{Tag: "pt-BR", Name: "Português (Brasil)"},
	{Tag: "fr", Name: "Français"},
	{Tag: "de", Name: "Deutsch"},
	{Tag: "ru", Name: "Русский"},
	{Tag: "it", Name: "Italiano"},
	{Tag: "tr", Name: "Türkçe"},
	{Tag: "id", Name: "Bahasa Indonesia"},
	{Tag: "vi", Name: "Tiếng Việt"},
	{Tag: "th", Name: "ไทย"},
	{Tag: "pl", Name: "Polski"},
}

// SavedRegion is the last region recorded, offered again by the selection overlay.
type SavedRegion struct {
	// DisplayID is the display's core.DisplayInfo.ID.
	DisplayID string `json:"displayID"`
	// Rect is the region in points local to the display.
	Rect geom.Rect `json:"rect"`
}

// Settings are the user's preferences.
type Settings struct {
	// HotKey starts a selection and stops a recording, in NSGo's key syntax ("alt+shift+r"); "" registers none. The default is the same on every platform: Option-Shift-R on macOS, Alt+Shift+R on Windows and Linux.
	HotKey string `json:"hotKey"`
	// ZoomMarkKey marks a zoom on the pointer while recording, in the same syntax; it is registered only while a recording runs, and "" registers none.
	ZoomMarkKey string `json:"zoomMarkKey"`
	// Countdown is the seconds counted down before recording starts: 0, 3 or 5.
	Countdown int `json:"countdown"`
	// LastCountdown is the countdown in seconds before it was turned off, which turning it on again restores; 0 when it was never turned off.
	LastCountdown int `json:"lastCountdown,omitempty"`
	// Format is what Save writes by default.
	Format Format `json:"format"`
	// FPS caps the recording's frame rate: 30 or 60.
	FPS int `json:"fps"`
	// GIFFPS is a GIF's frame rate: 10, 15 or 24.
	GIFFPS int `json:"gifFPS"`
	// GIFScale is a GIF's size in percent of the recording: 100, 75, 50 or 25.
	GIFScale int `json:"gifScale"`
	// ShowCursor draws the pointer; ShowClicks rings each click.
	ShowCursor bool `json:"showCursor"`
	ShowClicks bool `json:"showClicks"`
	// Codec is the recording's video codec.
	Codec recorder.Codec `json:"codec"`
	// AutoZoom zooms where the user clicked when the editor opens a recording that has a pointer sidecar; the editor's switch changes it for that recording only.
	AutoZoom bool `json:"autoZoom"`
	// ZoomScale is the zoom factor, in percent, of the zoom segments the editor and the zoom marks make: one of ZoomScales.
	ZoomScale int `json:"zoomScale"`
	// SaveDir is the folder Save writes to, "" for Reel in the user's videos directory: ~/Movies/Reel on macOS, ~/Videos/Reel on Windows and Linux (output.DefaultDir). SaveDirToken is the persisted access to it that a directory picker returned, for a sandboxed build; "" on platforms without folder grants.
	SaveDir      string `json:"saveDir"`
	SaveDirToken string `json:"saveDirToken"`
	// LastRegion is the last region recorded, nil before the first.
	LastRegion *SavedRegion `json:"lastRegion,omitempty"`
	// Recent lists the files saved last, newest first, at most MaxRecent.
	Recent []string `json:"recent,omitempty"`
	// Mode is the kind of target the quick panel chose last, which it offers again.
	Mode recorder.TargetKind `json:"mode"`
	// Aspect is the region's aspect ratio the quick panel chose last, one of Aspects' names; "" is a free region.
	Aspect string `json:"aspect"`
	// Language is the language Reel shows, one of Languages' tags; "" follows the system's.
	Language string `json:"language,omitempty"`
	// OnboardingDone is set once the user went through the first-run onboarding; Load sets it for settings stored before onboarding existed, so existing users skip it.
	OnboardingDone bool `json:"onboardingDone"`
}

// Defaults returns the settings of a new install.
func Defaults() Settings {
	return Settings{
		HotKey:      "alt+shift+r",
		ZoomMarkKey: "alt+shift+z",
		Countdown:   3,
		Format:      FormatMP4,
		FPS:         60,
		GIFFPS:      15,
		GIFScale:    50,
		ShowCursor:  true,
		ShowClicks:  false,
		Codec:       recorder.CodecH264,
		AutoZoom:    true,
		ZoomScale:   150,
	}
}

// Normalize returns s with every value a choice does not offer replaced by its default, a language Reel is not translated to by the system's, and Recent without empty paths, cut to MaxRecent.
func (s Settings) Normalize() Settings {
	d := Defaults()
	if !slices.Contains(Countdowns, s.Countdown) {
		s.Countdown = d.Countdown
	}
	if !slices.Contains(Countdowns, s.LastCountdown) {
		s.LastCountdown = 0
	}
	if s.Format != FormatMP4 && s.Format != FormatGIF {
		s.Format = d.Format
	}
	if !slices.Contains(FPSChoices, s.FPS) {
		s.FPS = d.FPS
	}
	if !slices.Contains(GIFFPSs, s.GIFFPS) {
		s.GIFFPS = d.GIFFPS
	}
	if !slices.Contains(GIFScales, s.GIFScale) {
		s.GIFScale = d.GIFScale
	}
	if !slices.Contains(ZoomScales, s.ZoomScale) {
		s.ZoomScale = d.ZoomScale
	}
	if s.Codec != recorder.CodecH264 && s.Codec != recorder.CodecHEVC {
		s.Codec = d.Codec
	}
	if s.LastRegion != nil && s.LastRegion.Rect.Empty() {
		s.LastRegion = nil
	}
	switch s.Mode {
	case recorder.TargetRegion, recorder.TargetDisplay, recorder.TargetWindow:
	default:
		s.Mode = d.Mode
	}
	if !slices.ContainsFunc(Aspects, func(a Aspect) bool { return a.Name == s.Aspect }) {
		s.Aspect = ""
	}
	if !slices.ContainsFunc(Languages, func(l Language) bool { return l.Tag == s.Language }) {
		s.Language = ""
	}
	// An entry Decode could not read, such as a number, is left empty; it names no file. The clone keeps the caller's slice.
	s.Recent = slices.DeleteFunc(slices.Clone(s.Recent), func(p string) bool { return p == "" })
	if len(s.Recent) > MaxRecent {
		s.Recent = s.Recent[:MaxRecent]
	}
	return s
}

// AddRecent returns s with path first in Recent, once, keeping at most MaxRecent entries. It does not change s's slice.
func (s Settings) AddRecent(path string) Settings {
	recent := make([]string, 0, MaxRecent)
	recent = append(recent, path)
	for _, p := range s.Recent {
		if p != path && len(recent) < MaxRecent {
			recent = append(recent, p)
		}
	}
	s.Recent = recent
	return s
}

// ToggleCountdown returns s with the countdown turned off when it is on, remembering its seconds, or else turned back on at the seconds it had, 3 when none are remembered.
func (s Settings) ToggleCountdown() Settings {
	if s.Countdown > 0 {
		s.LastCountdown, s.Countdown = s.Countdown, 0
		return s
	}
	s.Countdown = s.LastCountdown
	if s.Countdown <= 0 {
		s.Countdown = Defaults().Countdown
	}
	return s
}

// Options returns the recorder options the settings ask for, writing to out.
func (s Settings) Options(out string) recorder.Options {
	return recorder.Options{FPS: s.FPS, Codec: s.Codec, ShowCursor: s.ShowCursor, ShowClicks: s.ShowClicks, OutPath: out}
}

// Equal reports whether s and o hold the same values.
func (s Settings) Equal(o Settings) bool {
	if (s.LastRegion == nil) != (o.LastRegion == nil) || s.LastRegion != nil && *s.LastRegion != *o.LastRegion {
		return false
	}
	return slices.Equal(s.Recent, o.Recent) && s.HotKey == o.HotKey && s.ZoomMarkKey == o.ZoomMarkKey && s.Countdown == o.Countdown && s.LastCountdown == o.LastCountdown && s.Format == o.Format &&
		s.FPS == o.FPS && s.GIFFPS == o.GIFFPS && s.GIFScale == o.GIFScale && s.ShowCursor == o.ShowCursor &&
		s.ShowClicks == o.ShowClicks && s.Codec == o.Codec && s.SaveDir == o.SaveDir && s.SaveDirToken == o.SaveDirToken &&
		s.Mode == o.Mode && s.Aspect == o.Aspect && s.OnboardingDone == o.OnboardingDone && s.AutoZoom == o.AutoZoom && s.ZoomScale == o.ZoomScale &&
		s.Language == o.Language
}

// Decode reads settings from JSON: fields the document lacks keep their defaults, and values out of range are normalized. A field of the wrong type (a *json.UnmarshalTypeError) keeps its default while every other field keeps what it parsed to, and the error is returned with them, so one bad value does not reset the rest. Malformed JSON returns the defaults and the error.
func Decode(data []byte) (Settings, error) {
	s := Defaults()
	if err := json.Unmarshal(data, &s); err != nil {
		var typeErr *json.UnmarshalTypeError
		if !errors.As(err, &typeErr) {
			return Defaults(), err
		}
		return s.Normalize(), err
	}
	return s.Normalize(), nil
}

// Encode writes s as JSON.
func Encode(s Settings) ([]byte, error) { return json.Marshal(s) }

// onboardingKey is OnboardingDone's JSON name, which settings stored before onboarding existed lack.
const onboardingKey = "onboardingDone"

// Load reads the settings from the app's storage, the defaults when none are stored or they are not a JSON object; a field of the wrong type keeps its default and the others what was stored (Decode). Any stored JSON object is from a user who has used Reel, so unless it holds OnboardingDone as a boolean, as settings stored before onboarding existed do not, it comes back with OnboardingDone set and onboarding is skipped. Read in a computation, it subscribes it to changes of the key.
func Load(cx *core.Scope) Settings {
	v, ok := cx.Storage().GetItem(Key)
	if !ok {
		return Defaults()
	}
	s, _ := Decode([]byte(v))
	if obj, ok := object([]byte(v)); ok {
		var done bool
		if json.Unmarshal(obj[onboardingKey], &done) != nil {
			s.OnboardingDone = true
		}
	}
	return s
}

// object returns the top-level fields of data, and whether data is a JSON object.
func object(data []byte) (map[string]json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || fields == nil {
		return nil, false
	}
	return fields, true
}

// Save writes s to the app's storage.
func Save(cx *core.Scope, s Settings) error {
	data, err := Encode(s.Normalize())
	if err != nil {
		return err
	}
	return cx.Storage().SetItem(Key, string(data))
}
