package core

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"os"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// FileKind selects the write/parse contract of an ini file. Darner's files do
// not share one contract (ALICE-REVIEW §1.5, PLAN §14.1/14.5):
//   - settings.ini is sectioned, written UTF-8 (no BOM) with LF;
//   - menu_style.ini is flat key = value, written LF (F1 rewrites it sorted and
//     drops comments, the launcher preserves what it can);
//   - dlss5.ini is flat, whole-file encoded by Darner (canonical nine rows);
//   - controls.ini is flat, preserves its EOL and a UTF-8 BOM, and its keys
//     have aliases.
type FileKind int

const (
	KindSettings FileKind = iota
	KindMenuStyle
	KindDLSS5
	KindControls
)

// Stamp is the optimistic-lock snapshot of a file: existence, size and mtime.
type Stamp struct {
	Exists  bool
	Size    int64
	ModTime time.Time
}

func (s Stamp) equal(o Stamp) bool {
	if s.Exists != o.Exists || s.Size != o.Size {
		return false
	}
	if !s.Exists {
		return true
	}
	return s.ModTime.Equal(o.ModTime)
}

// ErrStampChanged means the file was modified (or created/removed) after it
// was read; the caller must reload before writing so concurrent edits (F1
// menu, a text editor, a sync client) are not silently overwritten.
var ErrStampChanged = errors.New("ini 文件已被其他程序修改，请重新加载后再改")

// StatStamp reads the current stamp of path; a missing file is an empty stamp.
func StatStamp(path string) (Stamp, error) {
	st, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Stamp{}, nil
		}
		return Stamp{}, err
	}
	return Stamp{Exists: true, Size: st.Size(), ModTime: st.ModTime()}, nil
}

// DecodeText decodes bytes as Darner does (mouse.rs decode_controls,
// settings.rs read_text): UTF-16 LE/BE by BOM, else UTF-8 with invalid bytes
// replaced by U+FFFD. It is not a code-page decoder; writing back as UTF-8
// loses ANSI/GBK comment bytes, which is why every write makes a .bak first.
func DecodeText(b []byte) string {
	if len(b) >= 2 {
		switch {
		case b[0] == 0xFF && b[1] == 0xFE:
			return decodeUTF16(b[2:], true)
		case b[0] == 0xFE && b[1] == 0xFF:
			return decodeUTF16(b[2:], false)
		}
	}
	if utf8.Valid(b) {
		return string(b)
	}
	var out strings.Builder
	out.Grow(len(b))
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size == 1 {
			out.WriteRune('\uFFFD')
			b = b[1:]
			continue
		}
		out.WriteRune(r)
		b = b[size:]
	}
	return out.String()
}

func decodeUTF16(b []byte, little bool) string {
	n := len(b) / 2
	words := make([]uint16, n)
	for i := 0; i < n; i++ {
		if little {
			words[i] = binary.LittleEndian.Uint16(b[2*i:])
		} else {
			words[i] = binary.BigEndian.Uint16(b[2*i:])
		}
	}
	return string(utf16.Decode(words))
}

func splitIniLines(text string) []string {
	text = strings.TrimPrefix(text, "\uFEFF")
	if text == "" {
		return nil
	}
	parts := strings.Split(text, "\n")
	// Rust str::lines: a final newline does not produce an extra empty line.
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	for i := range parts {
		parts[i] = strings.TrimSuffix(parts[i], "\r")
	}
	return parts
}

// Entry is one key = value line after trimming and without its inline
// comment; Line is 0-based.
type Entry struct {
	Line  int
	Key   string
	Value string
}

func parseEntry(line string) (key, value string, ok bool) {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, ";") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "[") {
		return "", "", false
	}
	eq := strings.IndexByte(t, '=')
	if eq < 0 {
		return "", "", false
	}
	key = strings.TrimSpace(t[:eq])
	rest := t[eq+1:]
	if i := strings.IndexAny(rest, ";#"); i >= 0 {
		rest = rest[:i]
	}
	return key, strings.TrimSpace(rest), true
}

func inlineComment(line string) (string, bool) {
	eq := strings.IndexByte(line, '=')
	if eq < 0 {
		return "", false
	}
	rest := line[eq+1:]
	i := strings.IndexAny(rest, ";#")
	if i < 0 {
		return "", false
	}
	return strings.TrimRight(rest[i:], " \t"), true
}

// INIFile is a line-preserving ini document.
type INIFile struct {
	Path     string
	Kind     FileKind
	Stamp    Stamp
	Lines    []string
	EOL      string
	UTF8BOM  bool
	Migrated bool
}

// LoadINIFile reads path. A missing file is returned as an empty document with
// Stamp.Exists false (not an error), so callers can show defaults and create
// the file on first change.
func LoadINIFile(path string, kind FileKind) (*INIFile, error) {
	stamp, err := StatStamp(path)
	if err != nil {
		return nil, err
	}
	f := &INIFile{Path: path, Kind: kind, Stamp: stamp, EOL: "\n"}
	if !stamp.Exists {
		return f, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	rawText := DecodeText(b)
	isUTF16 := len(b) >= 2 && ((b[0] == 0xFF && b[1] == 0xFE) || (b[0] == 0xFE && b[1] == 0xFF))
	if !isUTF16 && strings.HasPrefix(rawText, "\uFEFF") {
		f.UTF8BOM = true
	}
	if strings.Contains(rawText, "\r\n") {
		f.EOL = "\r\n"
	}
	f.Lines = splitIniLines(rawText)
	if kind == KindSettings {
		f.migrateRenamedKeys()
	}
	return f, nil
}

// LoadINIFileBytes builds a document from raw bytes (used by tests).
func LoadINIFileBytes(path string, kind FileKind, b []byte) *INIFile {
	rawText := DecodeText(b)
	isUTF16 := len(b) >= 2 && ((b[0] == 0xFF && b[1] == 0xFE) || (b[0] == 0xFE && b[1] == 0xFF))
	f := &INIFile{Path: path, Kind: kind, EOL: "\n", UTF8BOM: !isUTF16 && strings.HasPrefix(rawText, "\uFEFF")}
	if strings.Contains(rawText, "\r\n") {
		f.EOL = "\r\n"
	}
	f.Lines = splitIniLines(rawText)
	if kind == KindSettings {
		f.migrateRenamedKeys()
	}
	return f
}

// migrateRenamedKeys mirrors file.rs:50-59: an old key is read and saved as
// its current key, keeping the rest of the line (including inline comments).
func (f *INIFile) migrateRenamedKeys() {
	for i, line := range f.Lines {
		k, _, ok := parseEntry(line)
		if !ok {
			continue
		}
		if newKey, ok := renamedKey(k); ok && newKey != k {
			f.Lines[i] = strings.Replace(line, k, newKey, 1)
			f.Migrated = true
		}
	}
}

// Entries returns every key = value line in file order. Duplicate keys all
// appear; Value takes the last line of a key, as Darner does.
func (f *INIFile) Entries() []Entry {
	var out []Entry
	for i, line := range f.Lines {
		if k, v, ok := parseEntry(line); ok {
			out = append(out, Entry{Line: i, Key: k, Value: v})
		}
	}
	return out
}

// Value returns the value of key's last line (Darner's last-line-wins rule).
func (f *INIFile) Value(key string) (string, bool) {
	value := ""
	found := false
	for _, line := range f.Lines {
		if k, v, ok := parseEntry(line); ok && k == key {
			value, found = v, true
		}
	}
	return value, found
}

// Set writes key = value. An existing key's last line is replaced (keeping its
// inline comment); a new key is inserted at the end of its section (settings)
// or appended at the end of the file (flat files). This mirrors file.rs:88-126.
func (f *INIFile) Set(key, value, section string) {
	line := fmt.Sprintf("%s = %s", key, value)
	last := -1
	for i, l := range f.Lines {
		if k, _, ok := parseEntry(l); ok && k == key {
			last = i
		}
	}
	if last >= 0 {
		if c, ok := inlineComment(f.Lines[last]); ok {
			f.Lines[last] = line + " " + c
		} else {
			f.Lines[last] = line
		}
		return
	}
	if f.Kind != KindSettings || section == "" {
		f.Lines = append(f.Lines, line)
		return
	}
	header := "[" + section + "]"
	start := -1
	for i, l := range f.Lines {
		if strings.TrimSpace(l) == header {
			start = i
			break
		}
	}
	if start < 0 {
		f.Lines = append(f.Lines, "", header, line)
		return
	}
	end := len(f.Lines)
	for i := start + 1; i < len(f.Lines); i++ {
		if strings.HasPrefix(strings.TrimSpace(f.Lines[i]), "[") {
			end = i
			break
		}
	}
	after := start
	for i := end - 1; i > start; i-- {
		if _, _, ok := parseEntry(f.Lines[i]); ok {
			after = i
			break
		}
	}
	f.Lines = append(f.Lines, "")
	copy(f.Lines[after+2:], f.Lines[after+1:])
	f.Lines[after+1] = line
}

// SetControls updates a controls.ini key in place like mouse.rs upsert_ini_key:
// matching keys and aliases are case-insensitive, the first matching line is
// replaced, later aliases are removed so they cannot shadow the new value, and
// an absent key is appended. Existing comments/unrelated lines stay.
func (f *INIFile) SetControls(key, value string, aliases []string) {
	matches := func(k string) bool {
		if strings.EqualFold(k, key) {
			return true
		}
		for _, a := range aliases {
			if strings.EqualFold(k, a) {
				return true
			}
		}
		return false
	}
	var out []string
	replaced := false
	for _, raw := range f.Lines {
		trimmed := strings.TrimSpace(raw)
		code := trimmed
		if i := strings.IndexAny(code, ";#"); i >= 0 {
			code = code[:i]
		}
		code = strings.TrimSpace(code)
		if code != "" && !strings.HasPrefix(code, "[") {
			if eq := strings.IndexByte(code, '='); eq >= 0 && matches(strings.TrimSpace(code[:eq])) {
				if !replaced {
					out = append(out, fmt.Sprintf("%s = %s", key, value))
					replaced = true
				}
				continue
			}
		}
		out = append(out, raw)
	}
	if !replaced {
		if len(out) == 0 {
			out = append(out, "# Mouse & Keyboard controls for darner (editable live via F10 -> Controls)")
		}
		out = append(out, fmt.Sprintf("%s = %s", key, value))
	}
	f.Lines = out
}

// Text renders the document. settings.ini always ends with LF (file.rs:128-132);
// controls.ini keeps the original EOL; flat files keep theirs.
func (f *INIFile) Text() string {
	eol := "\n"
	if f.Kind == KindControls && f.EOL != "" {
		eol = f.EOL
	}
	if len(f.Lines) == 0 {
		if f.Kind == KindSettings {
			return "\n"
		}
		return ""
	}
	return strings.Join(f.Lines, eol) + eol
}

// Bytes renders UTF-8 bytes. Only controls.ini keeps a UTF-8 BOM it had;
// settings.ini/menu_style.ini/dlss5.ini are written as plain UTF-8.
func (f *INIFile) Bytes() []byte {
	text := f.Text()
	if f.Kind == KindControls && f.UTF8BOM {
		text = "\uFEFF" + text
	}
	return []byte(text)
}

// Save writes the file back as UTF-8 with a .bak backup, atomic temp+rename
// and the mtime/size optimistic lock.
func (f *INIFile) Save() error {
	newStamp, err := WriteFileChecked(f.Path, f.Bytes(), f.Stamp, true)
	if err != nil {
		return err
	}
	f.Stamp = newStamp
	return nil
}

// WriteFileChecked writes data to path after checking expected still matches
// the file's current stamp, making a raw .bak copy of the pre-write bytes when
// backup is true and the file exists, then atomically replacing path via a
// temporary file in the same directory.
func WriteFileChecked(path string, data []byte, expected Stamp, backup bool) (Stamp, error) {
	cur, err := StatStamp(path)
	if err != nil {
		return Stamp{}, err
	}
	if !cur.equal(expected) {
		return Stamp{}, ErrStampChanged
	}
	if err := os.MkdirAll(dirPath(path), 0o755); err != nil {
		return Stamp{}, err
	}
	if backup && cur.Exists {
		raw, err := os.ReadFile(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return Stamp{}, ErrStampChanged
			}
			return Stamp{}, err
		}
		if err := atomicReplace(path+".bak", raw); err != nil {
			return Stamp{}, fmt.Errorf(i18n.T("写前备份失败：%w"), err)
		}
	}
	if err := atomicReplace(path, data); err != nil {
		return Stamp{}, err
	}
	return StatStamp(path)
}

func atomicReplace(path string, data []byte) error {
	dir := dirPath(path)
	if dir == "" {
		dir = "."
	}
	perm := os.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		perm = st.Mode().Perm()
	}
	tmp, err := os.CreateTemp(dir, ".darner-dina-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		if err := os.Rename(tmpName, path); err == nil {
			return nil
		} else {
			lastErr = err
		}
		time.Sleep(time.Duration(20*(attempt+1)) * time.Millisecond)
	}
	_ = os.Remove(tmpName)
	return lastErr
}

// IsUTF8BOM returns whether bytes start with a UTF-8 BOM.
func IsUTF8BOM(b []byte) bool {
	return bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF})
}
