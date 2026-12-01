//go:build !darwin

package media

import (
	"context"
	"errors"
)

// unsupported is the Media of a platform without a media backend: every method returns errors.ErrUnsupported.
type unsupported struct{}

func (unsupported) Probe(string) (Info, error) { return Info{}, errors.ErrUnsupported }

func (unsupported) Trim(context.Context, string, string, Range) error { return errors.ErrUnsupported }

func (unsupported) Render(context.Context, string, string, Range, View, int, func(float64)) error {
	return errors.ErrUnsupported
}

func (unsupported) Frames(context.Context, string, Range, int, func(Frame) error) error {
	return errors.ErrUnsupported
}
