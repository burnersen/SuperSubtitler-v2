// SuperSubtitler-v2 (https://github.com/burnersen/SuperSubtitler-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only

// Package userr is the error a user can act on (kit 03, F3): what happened
// in plain words, what to do about it, and the technical cause for the log.
// The main package shows it; every other package only returns it.
package userr

// Error is an error the user can act on.
//
//	Msg  what happened, in plain words ("Cannot read film.mkv")
//	Hint what the user can do about it ("Check that the file exists.")
//	Err  the technical cause: goes to the log and stays reachable for
//	     errors.Is and errors.As, but is never the headline on screen
type Error struct {
	Msg  string
	Hint string
	Err  error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return e.Msg
	}
	return e.Msg + ": " + e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// New wraps err with a message and a hint for the user.
func New(err error, msg, hint string) error {
	return &Error{Msg: msg, Hint: hint, Err: err}
}
