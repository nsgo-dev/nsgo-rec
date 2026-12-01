//go:build !darwin

package media

import (
	"context"
	"errors"
)

// New returns the platform's Media; on this platform every method returns errors.ErrUnsupported. media_darwin.go provides New on macOS.
func New() Media { return unsupported{} }

type unsupported struct{}

func (unsupported) Probe(string) (Info, error) { return Info{}, errors.ErrUnsupported }

func (unsupported) Trim(context.Context, string, string, Range) error { return errors.ErrUnsupported }

func (unsupported) Frames(context.Context, string, Range, int, func(Frame) error) error {
	return errors.ErrUnsupported
}
