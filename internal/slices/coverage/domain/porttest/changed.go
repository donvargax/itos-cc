// Package porttest holds the in-memory fakes of the coverage domain's
// ports: Diff, a pull request's changes, Measurer, the merged coverage, and
// Appender, the step summary's file. None runs git or a go tool or touches
// a disk; each keeps what it was asked or given.
package porttest

import (
	"context"
	"io"

	"github.com/donvargax/itos-cc/internal/slices/coverage/domain"
)

// Diff is a fake domain.Diff: it answers Result, or Err when that is set,
// and keeps the base of each question in Asked.
type Diff struct {
	Result []domain.Change
	Err    error
	Asked  []string
}

var _ domain.Diff = (*Diff)(nil)

// Changes answers Err, or Result, for any base.
func (d *Diff) Changes(_ context.Context, base string) ([]domain.Change, error) {
	d.Asked = append(d.Asked, base)
	if d.Err != nil {
		return nil, d.Err
	}
	return d.Result, nil
}

// Measurer is a fake domain.Measurer: it answers Result, or Err when that
// is set, and keeps each Request in Requests.
type Measurer struct {
	Result   domain.Measured
	Err      error
	Requests []domain.Request
}

var _ domain.Measurer = (*Measurer)(nil)

// Measure answers Err, or Result, for any request.
func (m *Measurer) Measure(_ context.Context, req domain.Request, _ io.Writer) (domain.Measured, error) {
	m.Requests = append(m.Requests, req)
	if m.Err != nil {
		return domain.Measured{}, m.Err
	}
	return m.Result, nil
}

// Appender is a fake domain.Appender: the text appended to each file, by
// name, or Err when that is set.
type Appender struct {
	Files map[string]string
	Err   error
}

var _ domain.Appender = (*Appender)(nil)

// Append adds text to the file name.
func (a *Appender) Append(_ context.Context, name string, text []byte) error {
	if a.Err != nil {
		return a.Err
	}
	if a.Files == nil {
		a.Files = map[string]string{}
	}
	a.Files[name] += string(text)
	return nil
}
