package nimonstrate

import "errors"

const (
	exitOK          = 0
	exitFailure     = 1
	exitRejected    = 2
	exitRefused     = 3
	exitInterrupted = 130
)

type codedError struct {
	code    int
	message string
	cause   error
}

func (e *codedError) Error() string {
	if e.cause == nil {
		return e.message
	}
	if e.message == "" {
		return e.cause.Error()
	}
	return e.message + ": " + e.cause.Error()
}

func (e *codedError) Unwrap() error { return e.cause }

func rejected(message string) error {
	return &codedError{code: exitRejected, message: message}
}

func refused(message string) error {
	return &codedError{code: exitRefused, message: message}
}

func ExitCode(err error) int {
	if err == nil {
		return exitOK
	}
	var coded *codedError
	if errors.As(err, &coded) {
		return coded.code
	}
	return exitFailure
}
