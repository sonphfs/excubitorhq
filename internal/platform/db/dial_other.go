// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package db

import "syscall"

// setUserTimeout does nothing here: releases run on Linux only.
func setUserTimeout(string, string, syscall.RawConn) error { return nil }
