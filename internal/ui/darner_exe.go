package ui

import (
	"errors"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
)

// validateDarnerExeUI checks a manually picked Darner executable. Only the
// exact name darner.exe is accepted; versioned group-file names must be
// renamed first (core.ValidateDarnerExe gives the wording).
func validateDarnerExeUI(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New(i18n.T("未选择 darner.exe"))
	}
	return core.ValidateDarnerExe(path)
}
