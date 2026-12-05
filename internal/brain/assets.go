package brain

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	_ "image/gif" // DecodeConfig for the inventory's sizes
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Asset is one file the UI shows: an image, logo, icon, font, video or sound.
type Asset struct {
	Path   string   // relative to the project, with forward slashes
	Kind   string   // logo, icon, image, vector, font, video or audio
	Bytes  int64    //
	Width  int      // pixels, or an SVG's own size; 0 when unknown
	Height int      //
	UsedIn []string // project files that name it, sorted
}

// Inventory is what a project's UI draws on: its own asset files, and the
// fonts, icon sets and images it loads from the web.
type Inventory struct {
	Assets       []Asset
	More         int      // asset files past maxInventoryAssets, left out
	Fonts        []string // web font families, e.g. "Inter (Google Fonts)"
	IconSets     []string // e.g. "Lucide"
	RemoteImages []string // e.g. "picsum.photos ×6"
}

// Empty is whether the project shows no assets at all.
func (inv Inventory) Empty() bool {
	return len(inv.Assets) == 0 && inv.More == 0 && len(inv.Fonts) == 0 && len(inv.IconSets) == 0 && len(inv.RemoteImages) == 0
}

const (
	maxInventoryAssets = 80
	maxScannedFiles    = 4000
	maxSourceBytes     = 768 << 10
)

// The inventory's part of assets.md lies between these lines. SpinUI rewrites
// it; the rules above and below it are the project's own.
const (
	inventoryStart = "<!-- spinui:inventory — SpinUI keeps this part current from the project's files. Write the rules above it. -->"
	inventoryEnd   = "<!-- /spinui:inventory -->"
)

var assetKinds = map[string]string{
	".png": "image", ".jpg": "image", ".jpeg": "image", ".gif": "image", ".webp": "image", ".avif": "image", ".bmp": "image",
	".svg": "vector", ".ico": "icon",
	".woff": "font", ".woff2": "font", ".ttf": "font", ".otf": "font", ".eot": "font",
	".mp4": "video", ".webm": "video", ".mov": "video",
	".mp3": "audio", ".wav": "audio", ".ogg": "audio",
}

// sourceExts are the files that can name an asset: markup, styles, scripts.
var sourceExts = map[string]bool{
	".html": true, ".htm": true, ".css": true, ".scss": true, ".sass": true, ".less": true,
	".js": true, ".mjs": true, ".cjs": true, ".jsx": true, ".ts": true, ".tsx": true,
	".vue": true, ".svelte": true, ".astro": true, ".md": true, ".mdx": true,
	".json": true, ".webmanifest": true, ".xml": true, ".php": true, ".erb": true,
}

// skipDirs hold dependencies, build output and tool state, not the UI's own files.
var skipDirs = map[string]bool{
	"node_modules": true, "dist": true, "build": true, "out": true, "coverage": true,
	"target": true, "vendor": true, "venv": true, "__pycache__": true,
}

var (
	assetRefRe   = regexp.MustCompile(`(?i)[\w@%.\-/]+\.(?:png|jpe?g|gif|webp|avif|bmp|svg|ico|woff2?|ttf|otf|eot|mp4|webm|mov|mp3|wav|ogg)\b`)
	remoteURLRe  = regexp.MustCompile(`https?://[^\s"'()<>\x60]+`)
	svgSizeRe    = regexp.MustCompile(`(?is)<svg\b[^>]*>`)
	svgAttrRe    = regexp.MustCompile(`(?i)\b(width|height|viewBox)\s*=\s*["']([^"']+)["']`)
	remoteImgExt = regexp.MustCompile(`(?i)\.(?:png|jpe?g|gif|webp|avif|svg)(?:$|[?#])`)
)

// iconSets are icon libraries by a word in a URL or a package name.
var iconSets = []struct{ needle, name string }{
	{"lucide", "Lucide"}, {"phosphor", "Phosphor"}, {"tabler", "Tabler Icons"}, {"heroicons", "Heroicons"},
	{"fontawesome", "Font Awesome"}, {"font-awesome", "Font Awesome"}, {"material-symbols", "Material Symbols"},
	{"material+symbols", "Material Symbols"}, {"material+icons", "Material Icons"}, {"remixicon", "Remix Icon"},
	{"bootstrap-icons", "Bootstrap Icons"}, {"iconify", "Iconify"}, {"feather-icons", "Feather"}, {"react-icons", "react-icons"},
}

// imageHosts serve pictures even when the address has no image extension.
var imageHosts = map[string]bool{
	"images.unsplash.com": true, "picsum.photos": true, "api.dicebear.com": true, "ui-avatars.com": true,
	"i.pravatar.cc": true, "placehold.co": true, "via.placeholder.com": true, "images.pexels.com": true,
	"cdn.pixabay.com": true, "randomuser.me": true,
}

// ScanInventory lists the assets in projectAbs, where each is used, and what
// the UI loads from the web.
func ScanInventory(projectAbs string) Inventory {
	var inv Inventory
	if strings.TrimSpace(projectAbs) == "" {
		return inv
	}
	var assets []Asset
	used := map[string]map[string]bool{} // lower-case base name -> files naming it
	fonts := map[string]bool{}
	sets := map[string]bool{}
	hosts := map[string]int{}
	seen := 0
	_ = filepath.WalkDir(projectAbs, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != projectAbs && (strings.HasPrefix(name, ".") || skipDirs[name]) {
				return filepath.SkipDir
			}
			return nil
		}
		if seen++; seen > maxScannedFiles {
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(projectAbs, path)
		rel = filepath.ToSlash(rel)
		ext := strings.ToLower(filepath.Ext(name))
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if kind, ok := assetKinds[ext]; ok {
			a := Asset{Path: rel, Kind: refineKind(kind, rel), Bytes: info.Size()}
			a.Width, a.Height = assetSize(path, ext)
			assets = append(assets, a)
		}
		if sourceExts[ext] && info.Size() <= maxSourceBytes {
			data, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			for _, ref := range assetRefRe.FindAll(data, -1) {
				base := strings.ToLower(filepath.Base(string(ref)))
				if used[base] == nil {
					used[base] = map[string]bool{}
				}
				used[base][rel] = true
			}
			noteRemote(data, fonts, sets, hosts)
		}
		return nil
	})

	sort.Slice(assets, func(i, j int) bool { return assets[i].Path < assets[j].Path })
	for i := range assets {
		for f := range used[strings.ToLower(filepath.Base(assets[i].Path))] {
			if f != assets[i].Path {
				assets[i].UsedIn = append(assets[i].UsedIn, f)
			}
		}
		sort.Strings(assets[i].UsedIn)
	}
	if len(assets) > maxInventoryAssets {
		inv.More = len(assets) - maxInventoryAssets
		assets = assets[:maxInventoryAssets]
	}
	inv.Assets = assets
	inv.Fonts = sortedKeys(fonts)
	inv.IconSets = sortedKeys(sets)
	for _, h := range sortedKeys(hostSet(hosts)) {
		inv.RemoteImages = append(inv.RemoteImages, fmt.Sprintf("%s ×%d", h, hosts[h]))
	}
	return inv
}

// refineKind names logos and icons by their file names.
func refineKind(kind, rel string) string {
	base := strings.ToLower(filepath.Base(rel))
	dir := strings.ToLower(filepath.Dir(rel))
	switch {
	case kind == "font" || kind == "video" || kind == "audio":
		return kind
	case strings.Contains(base, "logo") || strings.Contains(base, "wordmark") || strings.Contains(base, "brandmark"):
		return "logo"
	case strings.Contains(base, "favicon") || strings.Contains(base, "apple-touch") || strings.HasPrefix(base, "icon") ||
		strings.Contains(dir, "icons"):
		return "icon"
	}
	return kind
}

// noteRemote records the web fonts, icon sets and remote images a source file loads.
func noteRemote(data []byte, fonts, sets map[string]bool, hosts map[string]int) {
	lower := bytes.ToLower(data)
	for _, s := range iconSets {
		if bytes.Contains(lower, []byte(s.needle)) {
			sets[s.name] = true
		}
	}
	for _, raw := range remoteURLRe.FindAll(data, -1) {
		u, err := url.Parse(strings.TrimRight(string(raw), ".,;"))
		if err != nil || u.Host == "" {
			continue
		}
		host := strings.ToLower(u.Host)
		switch {
		case host == "fonts.googleapis.com":
			for _, fam := range queryValues(u.RawQuery, "family") {
				if name := strings.TrimSpace(strings.SplitN(fam, ":", 2)[0]); name != "" {
					fonts[name+" (Google Fonts)"] = true
				}
			}
		case host == "api.fontshare.com":
			for _, fam := range queryValues(u.RawQuery, "f[]") {
				if name := strings.TrimSpace(strings.SplitN(fam, "@", 2)[0]); name != "" {
					fonts[name+" (Fontshare)"] = true
				}
			}
		case imageHosts[host] || remoteImgExt.MatchString(u.Path):
			hosts[host]++
		}
	}
}

// queryValues is every value of key in a raw query. Unlike url.ParseQuery it
// keeps a pair with a semicolon, as in Google Fonts' family=Inter:wght@400;700.
func queryValues(raw, key string) []string {
	var out []string
	for _, pair := range strings.Split(raw, "&") {
		k, v, _ := strings.Cut(pair, "=")
		if k, err := url.QueryUnescape(k); err != nil || k != key {
			continue
		}
		if v, err := url.QueryUnescape(v); err == nil {
			out = append(out, v)
		}
	}
	return out
}

func hostSet(hosts map[string]int) map[string]bool {
	out := make(map[string]bool, len(hosts))
	for h := range hosts {
		out[h] = true
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// assetSize reads an image's pixel size, or an SVG's own width and height.
func assetSize(path, ext string) (int, int) {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif":
		f, err := os.Open(path)
		if err != nil {
			return 0, 0
		}
		defer f.Close()
		cfg, _, err := image.DecodeConfig(f)
		if err != nil {
			return 0, 0
		}
		return cfg.Width, cfg.Height
	case ".webp":
		head := make([]byte, 30)
		f, err := os.Open(path)
		if err != nil {
			return 0, 0
		}
		defer f.Close()
		if n, _ := f.Read(head); n < 30 {
			return 0, 0
		}
		return webpSize(head)
	case ".svg":
		f, err := os.Open(path)
		if err != nil {
			return 0, 0
		}
		defer f.Close()
		head := make([]byte, 4096)
		n, _ := f.Read(head)
		return svgSize(head[:n])
	}
	return 0, 0
}

// webpSize reads the canvas size from a WebP file's first 30 bytes.
func webpSize(h []byte) (int, int) {
	if string(h[0:4]) != "RIFF" || string(h[8:12]) != "WEBP" {
		return 0, 0
	}
	switch string(h[12:16]) {
	case "VP8X": // extended: 24-bit width-1 and height-1
		w := int(h[24]) | int(h[25])<<8 | int(h[26])<<16
		ht := int(h[27]) | int(h[28])<<8 | int(h[29])<<16
		return w + 1, ht + 1
	case "VP8L": // lossless: 14 bits each, after the 0x2f signature
		if h[20] != 0x2f {
			return 0, 0
		}
		bits := binary.LittleEndian.Uint32(h[21:25])
		return int(bits&0x3fff) + 1, int((bits>>14)&0x3fff) + 1
	case "VP8 ": // lossy: after the 9d 01 2a start code
		if h[23] != 0x9d || h[24] != 0x01 || h[25] != 0x2a {
			return 0, 0
		}
		return int(binary.LittleEndian.Uint16(h[26:28]) & 0x3fff), int(binary.LittleEndian.Uint16(h[28:30]) & 0x3fff)
	}
	return 0, 0
}

// svgSize is an SVG's width and height, or its viewBox's when it has none.
func svgSize(head []byte) (int, int) {
	tag := svgSizeRe.Find(head)
	if tag == nil {
		return 0, 0
	}
	attrs := map[string]string{}
	for _, m := range svgAttrRe.FindAllSubmatch(tag, -1) {
		attrs[strings.ToLower(string(m[1]))] = string(m[2])
	}
	num := func(s string) int {
		s = strings.TrimSuffix(strings.TrimSpace(s), "px")
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || f <= 0 {
			return 0
		}
		return int(f + 0.5)
	}
	if w, h := num(attrs["width"]), num(attrs["height"]); w > 0 && h > 0 {
		return w, h
	}
	if vb := strings.Fields(strings.ReplaceAll(attrs["viewbox"], ",", " ")); len(vb) == 4 {
		return num(vb[2]), num(vb[3])
	}
	return 0, 0
}

// Markdown is the inventory as the part of assets.md SpinUI keeps current.
func (inv Inventory) Markdown() string {
	var b strings.Builder
	b.WriteString(inventoryStart + "\n## Asset Inventory\n\n")
	total := len(inv.Assets) + inv.More
	unused := 0
	for _, a := range inv.Assets {
		if len(a.UsedIn) == 0 && a.Kind != "font" {
			unused++
		}
	}
	switch {
	case total == 0:
		b.WriteString("No asset files in the project yet.\n")
	default:
		fmt.Fprintf(&b, "%d asset file%s", total, plural(total))
		if unused > 0 {
			fmt.Fprintf(&b, " · %d not used by any page, style or script", unused)
		}
		b.WriteString("\n\n| Asset | Kind | Size | Used in |\n|---|---|---|---|\n")
		for _, a := range inv.Assets {
			kind := a.Kind
			if a.Width > 0 && a.Height > 0 {
				kind += fmt.Sprintf(" · %d×%d", a.Width, a.Height)
			}
			usedIn := "—"
			if len(a.UsedIn) > 0 {
				shown := a.UsedIn
				if len(shown) > 3 {
					shown = shown[:3]
				}
				usedIn = strings.Join(shown, ", ")
				if more := len(a.UsedIn) - len(shown); more > 0 {
					usedIn += fmt.Sprintf(" +%d", more)
				}
			}
			fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", a.Path, kind, humanBytes(a.Bytes), usedIn)
		}
		if inv.More > 0 {
			fmt.Fprintf(&b, "\n… and %d more asset file%s.\n", inv.More, plural(inv.More))
		}
	}
	if len(inv.Fonts) > 0 || len(inv.IconSets) > 0 || len(inv.RemoteImages) > 0 {
		b.WriteString("\n")
	}
	if len(inv.Fonts) > 0 {
		b.WriteString("**Web fonts:** " + strings.Join(inv.Fonts, ", ") + "\n")
	}
	if len(inv.IconSets) > 0 {
		b.WriteString("**Icon sets:** " + strings.Join(inv.IconSets, ", ") + "\n")
	}
	if len(inv.RemoteImages) > 0 {
		b.WriteString("**Images from the web:** " + strings.Join(inv.RemoteImages, ", ") + "\n")
	}
	b.WriteString(inventoryEnd)
	return b.String()
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// assetsIntro opens an assets.md that SpinUI started itself, for its inventory.
const assetsIntro = "The rules for this app's logo, icons, imagery and fonts go here, above the inventory."

// HasAssetRules is whether assets.md says more than its title, the intro
// SpinUI starts it with, and the inventory: rules the project wrote itself.
func HasAssetRules(content string) bool {
	for _, line := range strings.Split(AssetRules(content), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") && line != assetsIntro {
			return true
		}
	}
	return false
}

// AssetRules is assets.md without the inventory SpinUI keeps: the rules the
// project wrote itself.
func AssetRules(content string) string {
	start := strings.Index(content, inventoryStart)
	if start < 0 {
		return strings.TrimSpace(content)
	}
	rest := content[start:]
	end := strings.Index(rest, inventoryEnd)
	if end < 0 {
		return strings.TrimSpace(content[:start])
	}
	return strings.TrimSpace(content[:start] + rest[end+len(inventoryEnd):])
}

// withInventory puts block in place of the inventory in content, or after it.
func withInventory(content, block string) string {
	start := strings.Index(content, inventoryStart)
	if start >= 0 {
		rest := content[start:]
		if end := strings.Index(rest, inventoryEnd); end >= 0 {
			return content[:start] + block + rest[end+len(inventoryEnd):]
		}
		return content[:start] + block
	}
	return strings.TrimRight(content, "\n") + "\n\n" + block
}

// RefreshAssetInventory brings the inventory in .spinui/assets.md up to date
// with the project's files, so the brain keeps tabs on every asset. It does
// nothing in a project without a brain folder, and writes only on a change.
func RefreshAssetInventory(projectAbs string) (bool, error) {
	if strings.TrimSpace(projectAbs) == "" {
		return false, nil
	}
	if info, err := os.Stat(filepath.Join(projectAbs, DirName)); err != nil || !info.IsDir() {
		return false, nil
	}
	doc, err := Read(projectAbs, "assets")
	if err != nil {
		return false, err
	}
	inv := ScanInventory(projectAbs)
	if inv.Empty() && !strings.Contains(doc.Content, inventoryStart) {
		return false, nil
	}
	content := doc.Content
	if !doc.Exists {
		content = "# Asset DNA\n\n" + assetsIntro
	}
	next := withInventory(content, inv.Markdown())
	if strings.TrimSpace(next) == strings.TrimSpace(doc.Content) {
		return false, nil
	}
	if _, err := Write(projectAbs, "assets", next); err != nil {
		return false, err
	}
	return true, nil
}
