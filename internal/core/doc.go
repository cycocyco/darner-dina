// Package core holds the launcher's logic that does not depend on MyGo:
// path discovery, ini read/write, the settings schema, profiles, launching
// and environment checks.
//
// M0 only verifies the native UI layer. M1 fills this package with pure Go
// code and unit tests that run on Linux.
package core
