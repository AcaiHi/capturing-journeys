package manifest

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const maxFileBytes = 2_000_000

var (
	importExts = []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".vue", ".svelte", ".css", ".scss", ".sass", ".less", ".json"}
	skipDirs   = map[string]bool{
		"node_modules": true,
		".git":         true,
		"dist":         true,
		"build":        true,
		".next":        true,
		".nuxt":        true,
	}
	codeSuffixes = map[string]bool{
		".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true,
		".vue": true, ".svelte": true, ".css": true, ".scss": true, ".sass": true, ".less": true,
	}

	// Regular expressions for JS/TS/CSS imports (type-only imports filtered explicitly).
	reFromImport    = regexp.MustCompile(`(?m)\b(?:import|export)\s+([^'"` + "`" + `;]*?)\s+from\s*['"]([^'"]+)['"]`)
	reSideEffectImp = regexp.MustCompile(`(?m)\bimport\s*['"]([^'"]+)['"]`)
	reDynamicImp    = regexp.MustCompile(`\bimport\s*\(\s*['"]([^'"]+)['"]\s*\)`)
	reRequire       = regexp.MustCompile(`\brequire\s*\(\s*['"]([^'"]+)['"]\s*\)`)
	reCSSImport     = regexp.MustCompile(`@import\s+(?:url\()?['"]([^'"]+)['"]`)

	reBlockComment  = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reLineComment   = regexp.MustCompile(`(^|[^:"'])//[^\n]*`)
	reTrailingComma = regexp.MustCompile(`,(\s*[}\]])`)
)

// SHA16 returns the first 16 hex characters of the SHA-1 digest.
func SHA16(data []byte) string {
	sum := sha1.Sum(data)
	return hex.EncodeToString(sum[:])[:16]
}

// FileHash hashes file contents with CRLF normalized to LF.
func FileHash(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return SHA16(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))), nil
}

// ValueHash hashes a JSON-serializable fact value canonically.
func ValueHash(v any) string {
	raw, _ := json.Marshal(v)
	return SHA16(raw)
}

// Context holds project paths, alias configuration, and cached dependency graphs.
type Context struct {
	Root         string
	UI           string
	ManifestPath string
	FactsPath    string
	ScreensDir   string
	CLIAlias     map[string]string
	EntriesAll   map[string]bool

	aliases     map[string]string
	importsMap  map[string][]string
	allCode     []string
	reverseDeps map[string]map[string]bool
}

// NewContext initializes a Context from root, relative ui dir, and optional alias flags ("@=src").
func NewContext(root, uiRel string, aliasArgs []string) (*Context, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(absRoot); err == nil {
		absRoot = resolved
	}
	absUI := uiRel
	if !filepath.IsAbs(absUI) {
		absUI = filepath.Join(absRoot, uiRel)
	}
	absUI = filepath.Clean(absUI)
	if resolved, err := filepath.EvalSymlinks(absUI); err == nil {
		absUI = resolved
	}
	cliAlias := map[string]string{}
	for _, item := range aliasArgs {
		k, v, ok := strings.Cut(item, "=")
		if ok && k != "" {
			cliAlias[k] = v
		}
	}
	return &Context{
		Root:         absRoot,
		UI:           absUI,
		ManifestPath: filepath.Join(absUI, "manifest.json"),
		FactsPath:    filepath.Join(absUI, "facts.json"),
		ScreensDir:   filepath.Join(absUI, "screens"),
		CLIAlias:     cliAlias,
		EntriesAll:   map[string]bool{},
		importsMap:   map[string][]string{},
	}, nil
}

// LoadManifest loads manifest.json and populates EntriesAll with existing entry file paths.
func (c *Context) LoadManifest() (*Manifest, error) {
	m, err := Load(c.ManifestPath)
	if err != nil {
		return nil, err
	}
	c.EntriesAll = map[string]bool{}
	for _, s := range m.Screens {
		if s.Entry == "" {
			continue
		}
		p := c.cleanAbs(filepath.Join(c.Root, filepath.FromSlash(s.Entry)))
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			c.EntriesAll[p] = true
		}
	}
	return m, nil
}

func (c *Context) cleanAbs(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
}

// Rel returns a forward-slash path relative to c.Root.
func (c *Context) Rel(p string) (string, error) {
	rel, err := filepath.Rel(c.Root, p)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

func isUnder(target, base string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")
}

// Aliases resolves path aliases from --alias and tsconfig/jsconfig compilerOptions.paths.
func (c *Context) Aliases() map[string]string {
	if c.aliases != nil {
		return c.aliases
	}
	out := map[string]string{}
	for _, name := range []string{"tsconfig.json", "tsconfig.app.json", "jsconfig.json"} {
		f := filepath.Join(c.Root, name)
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		text := string(raw)
		text = reBlockComment.ReplaceAllString(text, "")
		text = reLineComment.ReplaceAllString(text, "$1")
		text = reTrailingComma.ReplaceAllString(text, "$1")
		var parsed struct {
			CompilerOptions struct {
				BaseURL string              `json:"baseUrl"`
				Paths   map[string][]string `json:"paths"`
			} `json:"compilerOptions"`
		}
		if err := json.Unmarshal([]byte(text), &parsed); err != nil {
			continue
		}
		baseDir := c.Root
		if parsed.CompilerOptions.BaseURL != "" {
			baseDir = filepath.Join(c.Root, parsed.CompilerOptions.BaseURL)
		}
		for key, targets := range parsed.CompilerOptions.Paths {
			if strings.HasSuffix(key, "/*") && len(targets) > 0 && strings.HasSuffix(targets[0], "/*") {
				prefix := key[:len(key)-1]
				if _, exists := out[prefix]; !exists {
					targetDir := c.cleanAbs(filepath.Join(baseDir, targets[0][:len(targets[0])-2]))
					out[prefix] = targetDir
				}
			}
		}
	}
	for k, v := range c.CLIAlias {
		prefix := k
		if !strings.HasSuffix(prefix, "/") {
			prefix += "/"
		}
		out[prefix] = c.cleanAbs(filepath.Join(c.Root, v))
	}
	c.aliases = out
	return out
}

// ResolveImport resolves a relative or aliased module specifier from fromFile.
func (c *Context) ResolveImport(spec, fromFile string) string {
	var base string
	if strings.HasPrefix(spec, ".") {
		base = filepath.Clean(filepath.Join(filepath.Dir(fromFile), filepath.FromSlash(spec)))
	} else {
		for prefix, target := range c.Aliases() {
			if strings.HasPrefix(spec, prefix) {
				base = filepath.Clean(filepath.Join(target, filepath.FromSlash(spec[len(prefix):])))
				break
			}
		}
	}
	if base == "" {
		return ""
	}
	cands := make([]string, 0, 1+len(importExts)*2)
	cands = append(cands, base)
	for _, ext := range importExts {
		cands = append(cands, base+ext)
	}
	for _, ext := range importExts {
		cands = append(cands, filepath.Join(base, "index"+ext))
	}
	for _, cand := range cands {
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return c.cleanAbs(cand)
		}
	}
	return ""
}

// ImportsOf extracts direct resolved local imports from a source file.
func (c *Context) ImportsOf(file string) []string {
	if cached, ok := c.importsMap[file]; ok {
		return cached
	}
	ext := strings.ToLower(filepath.Ext(file))
	if !codeSuffixes[ext] {
		c.importsMap[file] = nil
		return nil
	}
	info, err := os.Stat(file)
	if err != nil || info.IsDir() || info.Size() > maxFileBytes {
		c.importsMap[file] = nil
		return nil
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		c.importsMap[file] = nil
		return nil
	}
	text := string(raw)
	seen := map[string]bool{}
	var out []string
	addSpec := func(spec string) {
		r := c.ResolveImport(spec, file)
		if r != "" && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}

	for _, m := range reFromImport.FindAllStringSubmatch(text, -1) {
		clause := strings.TrimSpace(m[1])
		// Ignore type-only imports/exports (import type ..., export type ...).
		if strings.HasPrefix(clause, "type ") || strings.HasPrefix(clause, "type{") || strings.HasPrefix(clause, "type\t") {
			continue
		}
		addSpec(m[2])
	}
	for _, rx := range []*regexp.Regexp{reSideEffectImp, reDynamicImp, reRequire, reCSSImport} {
		for _, m := range rx.FindAllStringSubmatch(text, -1) {
			addSpec(m[1])
		}
	}
	c.importsMap[file] = out
	return out
}

func (c *Context) skipped(file string) bool {
	if !isUnder(file, c.Root) {
		return true
	}
	if isUnder(file, c.UI) {
		return true
	}
	rel, err := filepath.Rel(c.Root, file)
	if err != nil {
		return true
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if skipDirs[part] {
			return true
		}
	}
	return false
}

func (c *Context) closurePaths(start string, stop map[string]bool) map[string]bool {
	seen := map[string]bool{}
	stack := []string{start}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[f] || c.skipped(f) || (stop != nil && stop[f] && f != start) {
			continue
		}
		if info, err := os.Stat(f); err != nil || info.IsDir() {
			continue
		}
		seen[f] = true
		stack = append(stack, c.ImportsOf(f)...)
	}
	return seen
}

func (c *Context) allCodeFiles() []string {
	if c.allCode != nil {
		return c.allCode
	}
	var out []string
	_ = filepath.WalkDir(c.Root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != c.Root && (skipDirs[d.Name()] || isUnder(path, c.UI)) {
				return filepath.SkipDir
			}
			return nil
		}
		if codeSuffixes[strings.ToLower(filepath.Ext(d.Name()))] {
			out = append(out, c.cleanAbs(path))
		}
		return nil
	})
	c.allCode = out
	return out
}

func (c *Context) ancestors(target string) map[string]bool {
	if c.reverseDeps == nil {
		rev := map[string]map[string]bool{}
		for _, f := range c.allCodeFiles() {
			for _, dep := range c.ImportsOf(f) {
				if rev[dep] == nil {
					rev[dep] = map[string]bool{}
				}
				rev[dep][f] = true
			}
		}
		c.reverseDeps = rev
	}
	seen := map[string]bool{}
	stack := []string{target}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for parent := range c.reverseDeps[cur] {
			if !seen[parent] {
				seen[parent] = true
				stack = append(stack, parent)
			}
		}
	}
	return seen
}

// ScreenFiles computes the map of dependent source files -> SHA16 hash for a screen.
// It expands downward from entry and upward to rendering ancestors plus their shared shell,
// excluding other screens' entries so unrelated pages do not taint this screen.
func (c *Context) ScreenFiles(s Screen) map[string]string {
	if s.Entry == "" {
		return map[string]string{}
	}
	entry := c.cleanAbs(filepath.Join(c.Root, filepath.FromSlash(s.Entry)))
	if info, err := os.Stat(entry); err != nil || info.IsDir() {
		return map[string]string{}
	}

	files := c.closurePaths(entry, nil)
	anc := c.ancestors(entry)
	for a := range anc {
		if !c.skipped(a) {
			files[a] = true
		}
	}
	for a := range anc {
		if c.skipped(a) {
			continue
		}
		for _, d := range c.ImportsOf(a) {
			if d == entry || anc[d] || c.EntriesAll[d] {
				continue
			}
			for f := range c.closurePaths(d, c.EntriesAll) {
				files[f] = true
			}
		}
	}

	out := make(map[string]string, len(files))
	for f := range files {
		rel, err := c.Rel(f)
		if err != nil {
			continue
		}
		h, err := FileHash(f)
		if err != nil {
			continue
		}
		out[rel] = h
	}
	return out
}

// EnvHash hashes playwright.config.ts, shared state helpers, and @playwright/test version.
func (c *Context) EnvHash() string {
	var buf bytes.Buffer
	addFile := func(p string) {
		raw, err := os.ReadFile(p)
		if err == nil {
			buf.Write(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")))
		}
		buf.WriteByte(0)
	}
	addFile(filepath.Join(c.UI, "playwright.config.ts"))
	for _, name := range []string{"_backend.ts", "_story.ts", "_shoot.ts"} {
		addFile(filepath.Join(c.UI, "states", name))
	}
	ver := ""
	if raw, err := os.ReadFile(filepath.Join(c.Root, "package.json")); err == nil {
		var pkg struct {
			Dependencies    map[string]string `json:"dependencies"`
			DevDependencies map[string]string `json:"devDependencies"`
		}
		if json.Unmarshal(raw, &pkg) == nil {
			if v, ok := pkg.DevDependencies["@playwright/test"]; ok {
				ver = v
			} else if v, ok := pkg.Dependencies["@playwright/test"]; ok {
				ver = v
			}
		}
	}
	buf.WriteString(ver)
	return SHA16(buf.Bytes())
}

// ComputeInputs builds the full Inputs snapshot for a screen.
func (c *Context) ComputeInputs(s Screen, facts map[string]any) *Inputs {
	files := c.ScreenFiles(s)
	fx := map[string]string{}
	for _, k := range s.Needs {
		if val, ok := facts[k]; ok {
			fx[k] = ValueHash(val)
		}
	}
	return &Inputs{
		Files: files,
		Facts: fx,
		Env:   c.EnvHash(),
	}
}

// SortedKeys returns map keys in lexicographical order.
func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
