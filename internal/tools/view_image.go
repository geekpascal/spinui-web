package tools

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif" // register decoders for image.DecodeConfig
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
)

// Image is a picture a tool hands to the model to look at (view_image). The
// agent passes it on as an image, when the model can see images.
type Image struct {
	Path     string // as shown to the user
	MimeType string
	DataURL  string // data:<mime>;base64,…
}

const maxViewImageBytes = 5 << 20

// isOutsidePath reports a path given the way the user names a file elsewhere
// on their computer: "~/…" or absolute.
func isOutsidePath(p string) bool {
	p = strings.TrimSpace(p)
	return p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) || filepath.IsAbs(p)
}

// imageType names a PNG, JPEG, GIF or WebP file from its first bytes.
func imageType(data []byte) (mime, name string) {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", "PNG"
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		return "image/jpeg", "JPEG"
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
		return "image/gif", "GIF"
	case len(data) > 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "image/webp", "WebP"
	}
	return "", ""
}

func (r *Registry) viewImageTool() Tool {
	return Tool{
		Name: "view_image",
		Description: "Look at an image: a screenshot, design, photo or icon, in the project (e.g. public/hero.png) or elsewhere on the user's computer " +
			"(e.g. ~/Downloads/mockup.png, which the user approves). The image is shown to you so you can describe it, match its design or check it. " +
			"PNG, JPEG, GIF or WebP, up to 5 MB. For SVG, read it as text with read_file.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{"type": "string", "description": "A project path, or a full path elsewhere such as ~/Desktop/screenshot.png"},
			},
			"required": []string{"path"},
		},
		// Only images outside the project ask first.
		NeedsApproval: func(args map[string]any) bool { return isOutsidePath(argString(args, "path")) },
		ApprovalLabel: ExternalFilesLabel,
		Describe: func(args map[string]any) (string, string) {
			p := argString(args, "path")
			shown, detail := p, "the image goes to the model"
			if abs, err := expandUserPath(p); err == nil {
				shown = tildePath(abs)
				if info, err := os.Stat(abs); err == nil && !info.IsDir() {
					detail = humanSize(info.Size()) + " · the image goes to the model"
				}
			}
			return "Look at " + shown, detail
		},
		Execute: func(args map[string]any) Result {
			p := argString(args, "path")
			if p == "" {
				return Result{Error: "path is required"}
			}
			var abs, shown string
			if isOutsidePath(p) {
				expanded, err := expandUserPath(p)
				if err != nil {
					return Result{Error: err.Error()}
				}
				real, err := checkExternalPath(expanded)
				if err != nil {
					return Result{Error: err.Error()}
				}
				abs, shown = real, tildePath(real)
			} else {
				// "public/hero.png" means the open project's public folder,
				// as it does for writes (ProjectForPath).
				if project := r.ProjectForPath(p); project != "" && !strings.HasPrefix(filepath.ToSlash(p), project+"/") {
					p = project + "/" + strings.TrimPrefix(filepath.ToSlash(p), "./")
				}
				scoped, err := r.resolveScopedPath(p)
				if err != nil {
					return Result{Error: err.Error()}
				}
				resolved, err := r.workspace.Resolve(scoped)
				if err != nil {
					return Result{Error: err.Error()}
				}
				abs, shown = resolved, scoped
			}
			info, err := os.Stat(abs)
			if err != nil {
				return Result{Error: fmt.Sprintf("%s does not exist", shown)}
			}
			if info.IsDir() {
				return Result{Error: fmt.Sprintf("%s is a folder; name an image in it", shown)}
			}
			if info.Size() > maxViewImageBytes {
				return Result{Error: fmt.Sprintf("%s is %s (max %s)", shown, humanSize(info.Size()), humanSize(maxViewImageBytes))}
			}
			data, err := os.ReadFile(abs)
			if err != nil {
				return Result{Error: err.Error()}
			}
			mime, kind := imageType(data)
			if mime == "" {
				if strings.EqualFold(filepath.Ext(abs), ".svg") {
					return Result{Error: fmt.Sprintf("%s is an SVG; read it as text with read_file instead", shown)}
				}
				return Result{Error: fmt.Sprintf("%s isn't a PNG, JPEG, GIF or WebP image", shown)}
			}
			size := ""
			if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
				size = fmt.Sprintf(", %d×%d", cfg.Width, cfg.Height)
			}
			return Result{
				Output: fmt.Sprintf("Showing you %s (%s%s, %s).", shown, kind, size, humanSize(info.Size())),
				Images: []Image{{
					Path:     shown,
					MimeType: mime,
					DataURL:  "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data),
				}},
			}
		},
	}
}
