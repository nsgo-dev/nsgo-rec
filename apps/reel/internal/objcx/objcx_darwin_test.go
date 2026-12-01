//go:build darwin

package objcx

import (
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

func foundation(t *testing.T) {
	t.Helper()
	if _, err := Framework("Foundation"); err != nil {
		t.Fatal(err)
	}
}

func TestFrameworkCached(t *testing.T) {
	a, err := Framework("Foundation")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Framework("Foundation")
	if a != b {
		t.Fatalf("second load returned %#x, want %#x", b, a)
	}
	if _, err := Framework("NoSuchFrameworkForRec"); err == nil {
		t.Fatal("loading a missing framework did not fail")
	}
}

func TestStringsURLsArrays(t *testing.T) {
	foundation(t)
	apple.WithAutoreleasePool(func() {
		if got := GoString(String("Recording 日本 ✓")); got != "Recording 日本 ✓" {
			t.Errorf("string round trip = %q", got)
		}
		if got := GoString(0); got != "" {
			t.Errorf("nil string = %q", got)
		}
		if got := URLPath(FileURL("/tmp/a b.mp4")); got != "/tmp/a b.mp4" {
			t.Errorf("URLPath = %q", got)
		}
		items := Items(Array(String("a"), String("b"), Number(3)))
		if len(items) != 3 || GoString(items[1]) != "b" || objc.Send[int64](items[2], Sel("longLongValue")) != 3 {
			t.Errorf("array items = %v", items)
		}
		if Items(0) != nil {
			t.Error("Items(nil) is not nil")
		}
	})
}

func TestError(t *testing.T) {
	foundation(t)
	if Error(0) != nil {
		t.Fatal("Error(nil) is not nil")
	}
	apple.WithAutoreleasePool(func() {
		nsErr := Class("NSError").Send(Sel("errorWithDomain:code:userInfo:"), String("RecTest"), -3801, objc.ID(0))
		err, ok := Error(nsErr).(*NSError)
		if !ok || err.Domain != "RecTest" || err.Code != -3801 || err.Description == "" {
			t.Fatalf("Error = %#v", err)
		}
	})
}

// recPingCalls counts recPing's calls. The class lives for the process and keeps the method of its first registration, so the counter is the package's and each run of the test resets it, which lets -count=N run it again.
var recPingCalls int

func TestRegisterClassOnce(t *testing.T) {
	foundation(t)
	recPingCalls = 0
	methods := []objc.MethodDef{{Cmd: Sel("recPing"), Fn: func(objc.ID, objc.SEL) { recPingCalls++ }}}
	a, err := RegisterClass("RecObjcxTestClass", []string{"NSObject", "NoSuchProtocol"}, methods)
	if err != nil {
		t.Fatal(err)
	}
	b, err := RegisterClass("RecObjcxTestClass", nil, nil)
	if err != nil || a != b {
		t.Fatalf("second registration = %#x, %v; want %#x", b, err, a)
	}
	obj := New("RecObjcxTestClass")
	obj.Send(Sel("recPing"))
	Release(obj)
	if recPingCalls != 1 {
		t.Fatalf("method ran %d times", recPingCalls)
	}
}

func TestTimes(t *testing.T) {
	d := 1500 * time.Millisecond
	ct := TimeOf(d)
	if ct.Value != 900 || ct.Timescale != 600 {
		t.Fatalf("TimeOf = %+v", ct)
	}
	if got, ok := ct.Duration(); !ok || got != d {
		t.Fatalf("Duration = %v %v", got, ok)
	}
	if _, ok := (CMTime{}).Duration(); ok {
		t.Fatal("invalid CMTime converted")
	}
	if _, ok := (CMTime{Value: 0, Timescale: 1, Flags: cmTimeValid | 1<<2}).Duration(); ok {
		t.Fatal("infinite CMTime converted")
	}
	r := TimeRange(time.Second, 2*time.Second)
	if r.Start.Value != 600 || r.Duration.Value != 1200 {
		t.Fatalf("TimeRange = %+v", r)
	}
}

func TestQueueRunsInOrder(t *testing.T) {
	q, err := NewQueue("dev.nsgo.reel.test")
	if err != nil {
		t.Fatal(err)
	}
	defer q.Release()
	got := make(chan int, 100)
	for i := range 100 {
		q.Async(func() { got <- i })
	}
	for want := range 100 {
		select {
		case i := <-got:
			if i != want {
				t.Fatalf("got %d, want %d", i, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("queue did not run")
		}
	}
}

func TestUptime(t *testing.T) {
	foundation(t)
	a := Uptime()
	b := Uptime()
	if a <= 0 || b < a {
		t.Fatalf("Uptime read %v then %v", a, b)
	}
}

func TestCoreGraphics(t *testing.T) {
	if err := LoadCoreGraphics(); err != nil {
		t.Fatal(err)
	}
	// Without a window server session there is no pointer to read, so only the call is checked.
	CursorLocation()
	if r, ok := WindowBounds(0xFFFFFFFF); ok {
		t.Fatalf("a missing window has bounds %+v", r)
	}
}
