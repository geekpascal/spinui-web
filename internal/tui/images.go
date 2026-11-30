package tui

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"spinui/internal/llm"
)

// Images reach the TUI three ways: a file dropped on the terminal (which
// pastes its path), Ctrl+V with an image on the clipboard, or a full path to
// an image typed into a message. Each becomes an attachment and appears in
// the text as [Image #n]; the token is what decides whether the image goes
// with a message, so deleting it drops the image.

// attachment is one image added in this session.
type attachment struct {
	name string // its file name, or "clipboard.png"
	mime string
	data []byte
}

// maxImageBytes matches the browser IDE's limit.
const maxImageBytes = 5 << 20

var imageTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp",
}

var imageTokenRE = regexp.MustCompile(`\[Image #(\d+)\]`)

func imageToken(n int) string { return fmt.Sprintf("[Image #%d]", n) }

// clipboardMsg carries what Ctrl+V found on the clipboard.
type clipboardMsg struct {
	data []byte
	err  error
}

// splitPaths splits text the way terminals paste dropped files: paths
// separated by spaces, each possibly in quotes, with spaces escaped by
// backslashes (except on Windows, where backslashes separate folders), or
// as file:// URLs.
func splitPaths(text string) []string {
	var out []string
	var cur strings.Builder
	quote, escaped, has := rune(0), false, false
	flush := func() {
		if has {
			out = append(out, cur.String())
		}
		cur.Reset()
		has = false
	}
	for _, r := range strings.TrimSpace(text) {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case r == '\\' && quote == 0 && runtime.GOOS != "windows":
			escaped, has = true, true
		case quote != 0 && r == quote:
			quote = 0
		case quote == 0 && (r == '\'' || r == '"'):
			quote, has = r, true
		case quote == 0 && unicode.IsSpace(r):
			flush()
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	flush()
	for i, p := range out {
		if u, err := url.Parse(p); err == nil && u.Scheme == "file" {
			out[i] = u.Path
		}
	}
	return out
}

// expandHome turns ~/x into the home folder's x.
func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// isImagePath reports whether path names an image file that exists. Only
// full paths count (/…, ~/…, C:\…), so a word like "logo.png" in a message
// stays text for the agent.
func isImagePath(path string) bool {
	if !filepath.IsAbs(path) && !strings.HasPrefix(path, "~/") {
		return false
	}
	if _, ok := imageTypes[strings.ToLower(filepath.Ext(path))]; !ok {
		return false
	}
	info, err := os.Stat(expandHome(path))
	return err == nil && info.Mode().IsRegular()
}

// droppedImages returns the paths in pasted text when every part of it is
// an image file: what a terminal pastes when images are dropped on it.
func droppedImages(text string) []string {
	paths := splitPaths(text)
	if len(paths) == 0 {
		return nil
	}
	for _, p := range paths {
		if !isImagePath(p) {
			return nil
		}
	}
	return paths
}

// readImage loads an image file as an attachment.
func readImage(path string) (attachment, error) {
	path = expandHome(path)
	mime := imageTypes[strings.ToLower(filepath.Ext(path))]
	if mime == "" {
		return attachment{}, fmt.Errorf("%s isn't a PNG, JPEG, GIF or WebP image", filepath.Base(path))
	}
	info, err := os.Stat(path)
	if err != nil {
		return attachment{}, err
	}
	if info.Size() > maxImageBytes {
		return attachment{}, fmt.Errorf("%s is %.1f MB; images can be up to 5 MB", filepath.Base(path), float64(info.Size())/(1<<20))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return attachment{}, err
	}
	return attachment{name: filepath.Base(path), mime: mime, data: data}, nil
}

// storedImages returns the attachments that tokens in text refer to, in
// order, for the model.
func storedImages(text string, images []attachment) []llm.StoredImage {
	var out []llm.StoredImage
	seen := map[int]bool{}
	for _, m := range imageTokenRE.FindAllStringSubmatch(text, -1) {
		n, _ := strconv.Atoi(m[1])
		if n < 1 || n > len(images) || seen[n] {
			continue
		}
		seen[n] = true
		a := images[n-1]
		out = append(out, llm.StoredImage{
			Path:     a.name,
			MimeType: a.mime,
			DataURL:  "data:" + a.mime + ";base64," + base64.StdEncoding.EncodeToString(a.data),
			Detail:   "auto",
		})
	}
	return out
}

// readClipboardImage is a command that reads an image from the clipboard,
// with the tools each system already has.
func readClipboardImage() tea.Msg {
	data, err := clipboardImage()
	return clipboardMsg{data: data, err: err}
}

var errNoClipboardImage = errors.New("there's no image on the clipboard")

// parseAppleScriptPNG decodes AppleScript's «data PNGf89504E47…».
func parseAppleScriptPNG(out string) ([]byte, error) {
	s := strings.TrimSpace(out)
	if !strings.HasPrefix(s, "«data PNGf") || !strings.HasSuffix(s, "»") {
		return nil, errNoClipboardImage
	}
	data, err := hex.DecodeString(strings.TrimSuffix(strings.TrimPrefix(s, "«data PNGf"), "»"))
	if err != nil || len(data) == 0 {
		return nil, errNoClipboardImage
	}
	return data, nil
}

func clipboardImage() ([]byte, error) {
	switch runtime.GOOS {
	case "darwin":
		// AppleScript prints the PNG data as «data PNGf89504E47…».
		out, err := exec.Command("osascript", "-e", "the clipboard as «class PNGf»").Output()
		if err != nil {
			return nil, errNoClipboardImage
		}
		return parseAppleScriptPNG(string(out))
	case "windows":
		script := "Add-Type -AssemblyName System.Windows.Forms; Add-Type -AssemblyName System.Drawing; " +
			"$i = [Windows.Forms.Clipboard]::GetImage(); if ($i) { $m = New-Object IO.MemoryStream; " +
			"$i.Save($m, [Drawing.Imaging.ImageFormat]::Png); [Convert]::ToBase64String($m.ToArray()) }"
		out, err := exec.Command("powershell", "-NoProfile", "-STA", "-Command", script).Output()
		if err != nil || len(strings.TrimSpace(string(out))) == 0 {
			return nil, errNoClipboardImage
		}
		return base64.StdEncoding.DecodeString(strings.TrimSpace(string(out)))
	default:
		for _, try := range [][]string{
			{"wl-paste", "--no-newline", "--type", "image/png"},
			{"xclip", "-selection", "clipboard", "-target", "image/png", "-out"},
		} {
			if _, err := exec.LookPath(try[0]); err != nil {
				continue
			}
			if out, err := exec.Command(try[0], try[1:]...).Output(); err == nil && len(out) > 0 {
				return out, nil
			}
		}
		return nil, errors.New("there's no image on the clipboard (reading it needs wl-paste or xclip)")
	}
}
