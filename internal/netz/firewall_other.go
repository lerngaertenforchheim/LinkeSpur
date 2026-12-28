//go:build !windows

package netz

import "errors"

func Firewall(string) Wall { return WallUnknown }

func OpenWall(string) error { return errors.New("Das geht nur unter Windows.") }

func Unblock(string) error { return errors.New("Das geht nur unter Windows.") }
