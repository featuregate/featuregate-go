package featuregate

import (
	"errors"
	"testing"
)

func TestErrorSentinelsAreDisjoint(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		want      error
		notWanted []error
	}{
		{
			name:      "configuration",
			err:       configurationError("test", "invalid"),
			want:      ErrConfiguration,
			notWanted: []error{ErrAuthentication, ErrRequest, ErrSnapshot, ErrClosed},
		},
		{
			name:      "snapshot",
			err:       &Error{Kind: ErrorKindSnapshot, Operation: "decode snapshot", Message: "invalid"},
			want:      ErrSnapshot,
			notWanted: []error{ErrAuthentication, ErrConfiguration, ErrRequest, ErrClosed},
		},
		{
			name:      "closed",
			err:       closedError("test"),
			want:      ErrClosed,
			notWanted: []error{ErrAuthentication, ErrConfiguration, ErrRequest, ErrSnapshot},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if !errors.Is(test.err, test.want) {
				t.Fatalf("errors.Is(%v, %v) = false", test.err, test.want)
			}

			for _, sentinel := range test.notWanted {
				if errors.Is(test.err, sentinel) {
					t.Errorf("errors.Is(%v, %v) = true", test.err, sentinel)
				}
			}
		})
	}
}
