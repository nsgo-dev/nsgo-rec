//go:build !darwin

package recorder

import (
	"context"
	"errors"
)

// New returns the platform's Recorder; on this platform every method returns errors.ErrUnsupported. recorder_darwin.go provides New on macOS.
func New() Recorder { return unsupported{} }

type unsupported struct{}

func (unsupported) Windows(context.Context) ([]WindowInfo, error) { return nil, errors.ErrUnsupported }

func (unsupported) Codecs(context.Context) ([]Codec, error) { return nil, errors.ErrUnsupported }

func (unsupported) Start(context.Context, Target, Options) (Session, error) {
	return nil, errors.ErrUnsupported
}
