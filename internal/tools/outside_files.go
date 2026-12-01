package tools

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"

	"spinui/internal/config"
	"spinui/internal/paths"
)

// Files elsewhere on the user's computer. The agent's other file tools only
// see the open project; these two reach outside it, one path at a time and
// always with the user's approval (NeedsApproval is true for every call, even
// with auto-approve on). Places that hold secrets are refused outright.

// ExternalFilesLabel is what an approval card for these tools says they touch.
const ExternalFilesLabel = "Outside this project"

const (
	maxImportBytes       = 50 << 20 // a copied file
	maxExternalReadBytes = 20 << 20 // a file read for its text
	defaultExternalChars = 40_000   // text returned per call
	maxExternalChars     = 120_000
)

// expandUserPath turns "~/Downloads/x.png" into an absolute path. Only
// absolute and home-relative paths are accepted: a bare "x.png" would be
// ambiguous next to the project's own files.
func expandUserPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", fmt.Errorf("a path is required")
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, p[1:])
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("give the full path (for example ~/Downloads/photo.jpg); %q is relative", p)
	}
	return filepath.Clean(p), nil
}

// tildePath shows a path the way the user would type it.
func tildePath(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	// Paths may come resolved (symlinks followed), so match the home folder
	// both as given and resolved.
	for _, h := range []string{home, realOrSelf(home)} {
		if p == h {
			return "~"
		}
		if strings.HasPrefix(p, h+string(filepath.Separator)) {
			return "~" + p[len(h):]
		}
	}
	return p
}

// privateDirs are folders (matched as path components, case-insensitively)
// that hold keys, passwords, cookies or mail.
var privateDirs = []string{
	".ssh", ".gnupg", ".aws", ".azure", ".kube", ".docker", ".password-store",
	"keychains", "cookies", "mail", "messages", ".config/gcloud", ".config/gh",
	"application support/google/chrome", "application support/bravesoftware",
	"application support/microsoft edge", "application support/firefox",
	"application support/1password", "mozilla/firefox", "google/chrome/user data",
	"microsoft/edge/user data", "microsoft/credentials", "microsoft/protect",
	"library/safari",
}

// privateNames are file names (case-insensitive) that hold secrets.
var privateNames = []string{
	".netrc", ".git-credentials", ".pypirc", ".npmrc", ".pgpass", "credentials",
	"credentials.json", "id_rsa", "id_dsa", "id_ecdsa", "id_ed25519",
}

// privateExts are extensions of key and password files.
var privateExts = []string{".pem", ".key", ".p12", ".pfx", ".keychain", ".keychain-db", ".kdbx", ".ppk", ".jks", ".keystore"}

// checkExternalPath resolves p (following symlinks, so a link can't point
// around the rules) and refuses places that are private or not the user's.
func checkExternalPath(p string) (string, error) {
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("%s does not exist", tildePath(p))
		}
		return "", err
	}
	if err := refusePrivate(real); err != nil {
		return "", err
	}
	if !underAllowedRoot(real) {
		return "", fmt.Errorf("%s is outside your home folder and drives SpinUI may read; copy it somewhere under your home folder first", tildePath(real))
	}
	return real, nil
}

func refusePrivate(real string) error {
	lower := strings.ToLower(filepath.ToSlash(real))
	refuse := fmt.Errorf("%s is in a private place (keys, passwords, browser or mail data), so SpinUI won't read it", tildePath(real))
	for _, dir := range privateDirs {
		if strings.Contains(lower+"/", "/"+dir+"/") {
			return refuse
		}
	}
	base := strings.ToLower(filepath.Base(real))
	for _, name := range privateNames {
		if base == name {
			return refuse
		}
	}
	for _, ext := range privateExts {
		if strings.HasSuffix(base, ext) {
			return refuse
		}
	}
	if base == ".env" || (strings.HasPrefix(base, ".env.") && !isEnvTemplate(base)) || strings.HasSuffix(base, ".env") {
		return fmt.Errorf("%s holds environment secrets, so SpinUI won't read it", tildePath(real))
	}
	// SpinUI's own settings (API keys) and data (chats).
	for _, dir := range spinuiDirs() {
		if dir != "" && (real == dir || strings.HasPrefix(real, dir+string(filepath.Separator))) {
			return fmt.Errorf("%s is SpinUI's own settings or data", tildePath(real))
		}
	}
	return nil
}

func isEnvTemplate(base string) bool {
	for _, suffix := range []string{".example", ".sample", ".template", ".dist"} {
		if strings.HasSuffix(base, suffix) {
			return true
		}
	}
	return false
}

func spinuiDirs() []string {
	var out []string
	if d, err := config.Dir(); err == nil {
		out = append(out, realOrSelf(d))
	}
	if d, err := paths.DataRoot(); err == nil {
		out = append(out, realOrSelf(d))
	}
	return out
}

func realOrSelf(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// underAllowedRoot: the user's home folder, removable drives and the temp
// folder; on Windows any drive except the system's own folders.
func underAllowedRoot(real string) bool {
	within := func(root string) bool {
		root = realOrSelf(root)
		return root != "" && (real == root || strings.HasPrefix(real, root+string(filepath.Separator)))
	}
	if home, err := os.UserHomeDir(); err == nil && within(home) {
		return true
	}
	if within(os.TempDir()) {
		return true
	}
	if runtime.GOOS == "windows" {
		for _, env := range []string{"SystemRoot", "ProgramData", "ProgramFiles", "ProgramFiles(x86)"} {
			if v := os.Getenv(env); v != "" && within(v) {
				return false
			}
		}
		return true
	}
	for _, root := range []string{"/Volumes", "/media", "/mnt", "/run/media"} {
		if within(root) {
			return true
		}
	}
	return false
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}

func argString(args map[string]any, key string) string {
	s, _ := args[key].(string)
	return strings.TrimSpace(s)
}

// importDest is where import_file puts the file: the given project path, or
// the source's name at the open project's root.
func (r *Registry) importDest(args map[string]any, source string) string {
	dest := argString(args, "path")
	if dest == "" {
		dest = filepath.Base(source)
	}
	dest = filepath.ToSlash(dest)
	if project := r.ProjectForPath(dest); project != "" && !strings.HasPrefix(dest, project+"/") {
		dest = project + "/" + dest
	}
	return dest
}

func (r *Registry) importFileTool() Tool {
	return Tool{
		Name: "import_file",
		Description: "Copy a file from elsewhere on the user's computer (e.g. ~/Downloads/hero.jpg) into the open project. " +
			"Use it when the user points at an image, font, document or other asset outside the project. The user approves each copy.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"source": map[string]any{"type": "string", "description": "Full path of the file to copy, e.g. ~/Downloads/hero.jpg or /Users/me/Desktop/logo.svg"},
				"path":   map[string]any{"type": "string", "description": "Where to put it in the project, e.g. public/images/hero.jpg (default: the file's name at the project root)"},
				"overwrite": map[string]any{
					"type":        "boolean",
					"description": "Replace a file already at path (default false)",
				},
			},
			"required": []string{"source"},
		},
		NeedsApproval: func(map[string]any) bool { return true },
		ApprovalLabel: ExternalFilesLabel,
		Describe: func(args map[string]any) (string, string) {
			source := argString(args, "source")
			shown := source
			size := ""
			if abs, err := expandUserPath(source); err == nil {
				shown = tildePath(abs)
				if info, err := os.Stat(abs); err == nil && !info.IsDir() {
					size = " (" + humanSize(info.Size()) + ")"
				}
			}
			return "Copy " + shown + " into this project", "to " + r.importDest(args, source) + size
		},
		Execute: func(args map[string]any) Result {
			source, err := expandUserPath(argString(args, "source"))
			if err != nil {
				return Result{Error: err.Error()}
			}
			real, err := checkExternalPath(source)
			if err != nil {
				return Result{Error: err.Error()}
			}
			info, err := os.Stat(real)
			if err != nil {
				return Result{Error: err.Error()}
			}
			if info.IsDir() {
				return Result{Error: fmt.Sprintf("%s is a folder; copy files one at a time", tildePath(real))}
			}
			if info.Size() > maxImportBytes {
				return Result{Error: fmt.Sprintf("%s is %s (max %s)", tildePath(real), humanSize(info.Size()), humanSize(maxImportBytes))}
			}

			dest, note, err := r.mapProjectPath(r.importDest(args, source))
			if err != nil {
				return Result{Error: err.Error()}
			}
			if err := checkWritablePath(dest); err != nil {
				return Result{Error: err.Error()}
			}
			abs, err := r.workspace.Resolve(dest)
			if err != nil {
				return Result{Error: fmt.Sprintf("cannot write %s: %v", dest, err)}
			}
			overwrite, _ := args["overwrite"].(bool)
			if _, err := os.Stat(abs); err == nil && !overwrite {
				return Result{Error: fmt.Sprintf("%s already exists; pass overwrite: true to replace it, or choose another path", dest)}
			}
			data, err := os.ReadFile(real)
			if err != nil {
				return Result{Error: fmt.Sprintf("cannot read %s: %v", tildePath(real), err)}
			}
			if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
				return Result{Error: fmt.Sprintf("cannot create folder for %s: %v", dest, err)}
			}
			r.SnapshotBeforeWrite(dest)
			if err := writeFileAtomic(abs, data, 0o644); err != nil {
				return Result{Error: fmt.Sprintf("cannot write %s: %v", dest, err)}
			}
			return Result{Output: fmt.Sprintf("Copied %s (%s) to %s%s", tildePath(real), humanSize(info.Size()), dest, note)}
		},
	}
}

func (r *Registry) readExternalFileTool() Tool {
	return Tool{
		Name: "read_external_file",
		Description: "Read the text of a file elsewhere on the user's computer (text, Markdown, CSV, JSON, code or PDF), e.g. ~/Desktop/notes.pdf, " +
			"to use its content in the project. The user approves each file. For images and other assets use import_file instead.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path":      map[string]any{"type": "string", "description": "Full path, e.g. ~/Documents/brief.pdf"},
				"offset":    map[string]any{"type": "integer", "description": "Character to start from, to read a long file in parts (default 0)"},
				"max_chars": map[string]any{"type": "integer", "description": fmt.Sprintf("Most characters to return (default %d, max %d)", defaultExternalChars, maxExternalChars)},
			},
			"required": []string{"path"},
		},
		NeedsApproval: func(map[string]any) bool { return true },
		ApprovalLabel: ExternalFilesLabel,
		Describe: func(args map[string]any) (string, string) {
			p := argString(args, "path")
			shown, detail := p, "its text goes to the model"
			if abs, err := expandUserPath(p); err == nil {
				shown = tildePath(abs)
				if info, err := os.Stat(abs); err == nil && !info.IsDir() {
					detail = humanSize(info.Size()) + " · its text goes to the model"
				}
			}
			return "Read " + shown, detail
		},
		Execute: func(args map[string]any) Result {
			p, err := expandUserPath(argString(args, "path"))
			if err != nil {
				return Result{Error: err.Error()}
			}
			real, err := checkExternalPath(p)
			if err != nil {
				return Result{Error: err.Error()}
			}
			info, err := os.Stat(real)
			if err != nil {
				return Result{Error: err.Error()}
			}
			if info.IsDir() {
				return Result{Error: fmt.Sprintf("%s is a folder; name a file in it", tildePath(real))}
			}
			if info.Size() > maxExternalReadBytes {
				return Result{Error: fmt.Sprintf("%s is %s (max %s)", tildePath(real), humanSize(info.Size()), humanSize(maxExternalReadBytes))}
			}
			text, kind, err := externalText(real)
			if err != nil {
				return Result{Error: err.Error()}
			}
			return Result{Output: pageText(tildePath(real), kind, text, args)}
		},
	}
}

// externalText returns a file's text and what kind of file it was.
func externalText(path string) (text, kind string, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	if bytes.HasPrefix(data, []byte("%PDF-")) || strings.EqualFold(filepath.Ext(path), ".pdf") {
		text, pages, err := pdfText(data)
		if err != nil {
			return "", "", err
		}
		return text, fmt.Sprintf("PDF, %d %s", pages, pageWord(pages)), nil
	}
	head := data
	if len(head) > 8000 {
		head = head[:8000]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return "", "", fmt.Errorf("%s is a binary file (an image, archive or app?); use import_file to copy it into the project", tildePath(path))
	}
	if !utf8.Valid(data) {
		data = bytes.ToValidUTF8(data, []byte("�"))
	}
	return string(data), "text", nil
}

func pageWord(n int) string {
	if n == 1 {
		return "page"
	}
	return "pages"
}

// pdfText extracts a PDF's text. The parser can panic on a damaged file, which
// becomes an error here.
func pdfText(data []byte) (text string, pages int, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("could not read this PDF (%v); it may be damaged or encrypted", p)
		}
	}()
	reader, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", 0, fmt.Errorf("could not read this PDF: %v", err)
	}
	plain, err := reader.GetPlainText()
	if err != nil {
		return "", 0, fmt.Errorf("could not read this PDF's text: %v", err)
	}
	var b bytes.Buffer
	if _, err := io.Copy(&b, io.LimitReader(plain, 8*maxExternalChars)); err != nil {
		return "", 0, err
	}
	text = strings.TrimSpace(b.String())
	if text == "" {
		return "", 0, fmt.Errorf("this PDF has no text layer (a scan?); SpinUI can't read scanned pages")
	}
	return text, reader.NumPage(), nil
}

// pageText returns the requested slice of text with a header, and says how to
// read on when there is more.
func pageText(shown, kind, text string, args map[string]any) string {
	offset := intArg(args, "offset", 0)
	limit := intArg(args, "max_chars", defaultExternalChars)
	if limit <= 0 || limit > maxExternalChars {
		limit = maxExternalChars
	}
	runes := []rune(text)
	if offset < 0 || offset > len(runes) {
		offset = 0
	}
	end := offset + limit
	if end > len(runes) {
		end = len(runes)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s, %d characters)\n\n", shown, kind, len(runes))
	b.WriteString(string(runes[offset:end]))
	if end < len(runes) {
		fmt.Fprintf(&b, "\n\n[… %d more characters; call read_external_file again with offset %d]", len(runes)-end, end)
	}
	return b.String()
}

func intArg(args map[string]any, key string, def int) int {
	switch v := args[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return def
}
