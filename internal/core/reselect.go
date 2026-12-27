package core

import (
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"io"
	"os"
	"strings"
)

// Helpers for the overview 环境检查「重新选择」buttons. Rows whose location
// Darner fixes relative to darner.exe (DLSS 5 dll, D3D12Core.dll) cannot be
// pointed elsewhere, so reselecting copies the chosen file into place. Rows
// Darner resolves through the environment (DLSS/FSR SDK folders) persist a
// manual folder that launch injects as DARNER_DLSS_PATH / DARNER_FSR_PATH.

// InstallBesideExe copies src to dst (creating dst's folder), via a temp
// file + rename so a failed copy never leaves a truncated dll behind.
// Selecting the file already in place is a no-op.
func InstallBesideExe(src, dst string) error {
	if samePath(src, dst) {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if st, err := in.Stat(); err != nil || st.IsDir() {
		if err == nil {
			err = fmt.Errorf(i18n.T("%s 是目录"), src)
		}
		return err
	}
	if err := os.MkdirAll(dirPath(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".darner-dina-tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ValidateDLSS5File checks a user-picked nvngx_dlssnr.dll: right name and
// the exact size Darner requires.
func ValidateDLSS5File(path string) error {
	if !strings.EqualFold(basePath(path), DLSS5RuntimeName) {
		return fmt.Errorf(i18n.T("请选择 %s（当前为 %s）"), DLSS5RuntimeName, basePath(path))
	}
	size, ok := fileSize(path)
	if !ok {
		return fmt.Errorf(i18n.T("无法读取 %s"), path)
	}
	if size != DLSS5RuntimeSize {
		return fmt.Errorf(i18n.T("%s 大小不符（实际 %d 字节，应为 %d）"), DLSS5RuntimeName, size, DLSS5RuntimeSize)
	}
	return nil
}

// ValidateD3D12File checks a user-picked D3D12Core.dll by name.
func ValidateD3D12File(path string) error {
	if !strings.EqualFold(basePath(path), "D3D12Core.dll") {
		return fmt.Errorf(i18n.T("请选择 D3D12Core.dll（当前为 %s）"), basePath(path))
	}
	if !fileExists(path) {
		return fmt.Errorf(i18n.T("无法读取 %s"), path)
	}
	return nil
}

// DataDirFromSettingsFile derives the data directory from a picked
// settings.ini: Darner stores it at <data>\<TitleID>\settings.ini, so the
// data directory is the TitleID folder's parent. Pointing DataDir there
// re-points settings.ini, menu_style.ini and dlss5.ini together.
func DataDirFromSettingsFile(path, titleID string) (string, error) {
	if !strings.EqualFold(basePath(path), SettingsFileName) {
		return "", fmt.Errorf(i18n.T("请选择 %s（当前为 %s）"), SettingsFileName, basePath(path))
	}
	if !fileExists(path) {
		return "", fmt.Errorf(i18n.T("无法读取 %s"), path)
	}
	idDir := dirPath(path)
	if titleID != "" && !strings.EqualFold(basePath(idDir), titleID) {
		return "", fmt.Errorf(i18n.T("所选 %s 不在 TitleID 目录 %s 下，无法据此定位数据目录"), SettingsFileName, titleID)
	}
	data := dirPath(idDir)
	if data == "" || samePath(data, idDir) {
		return "", errors.New(i18n.T("无法从所选设置文件推导数据目录"))
	}
	return data, nil
}

// InterpretSDKDir reads a user-picked folder as DLSS and/or FSR SDK
// locations. The pick may be a Darner folder containing dlss\/fsr\ (or the
// downloaded nvidia-sdk\/amd-fidelityfx\), or one SDK folder itself.
// Either result may be empty; both empty is an error.
func InterpretSDKDir(dir string) (dlssDir, fsrDir string, err error) {
	if !dirExists(dir) {
		return "", "", fmt.Errorf(i18n.T("所选目录不存在：%s"), dir)
	}
	switch strings.ToLower(basePath(dir)) {
	case "dlss", "nvidia-sdk":
		dlssDir = dir
	case "fsr", "amd-fidelityfx":
		fsrDir = dir
	}
	if dlssDir == "" {
		for _, name := range []string{"dlss", "nvidia-sdk"} {
			if cand := joinPath(dir, name); dirExists(cand) {
				dlssDir = cand
				break
			}
		}
	}
	if fsrDir == "" {
		for _, name := range []string{"fsr", "amd-fidelityfx"} {
			if cand := joinPath(dir, name); dirExists(cand) {
				fsrDir = cand
				break
			}
		}
	}
	if dlssDir == "" && fsrDir == "" {
		return "", "", errors.New(i18n.T("所选目录里没有 dlss / fsr（或 nvidia-sdk / amd-fidelityfx）文件夹"))
	}
	return dlssDir, fsrDir, nil
}
