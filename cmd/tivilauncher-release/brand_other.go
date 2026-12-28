//go:build !windows

package main

import "errors"

// addIcon is for the programs of Windows. Those of Linux have theirs in the package.
func addIcon(string) error { return errors.New("only Windows adds icons") }
