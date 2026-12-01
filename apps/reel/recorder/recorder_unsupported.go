//go:build !darwin

package recorder

import (
	"context"
	"errors"
)

// unsupported is the Recorder of a platform without capture: every method returns errors.ErrUnsupported and its Caps are all false. A platform's New returns it until that platform's recorder lands, and a platform recorder may return it on a system too old to capture.
type unsupported struct{}

func (unsupported) Caps() Caps { return Caps{} }

func (unsupported) Windows(context.Context) ([]WindowInfo, error) { return nil, errors.ErrUnsupported }

func (unsupported) Codecs(context.Context) ([]Codec, error) { return nil, errors.ErrUnsupported }

func (unsupported) Start(context.Context, Target, Options) (Session, error) {
	return nil, errors.ErrUnsupported
}
