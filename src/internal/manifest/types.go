package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ValidKinds defines allowed screen kind values in manifest.json.
var ValidKinds = map[string]bool{
	"main":   true,
	"sub":    true,
	"extra":  true,
	"manual": true,
	"setup":  true,
}

// ValidStabilities defines allowed stability values in manifest.json.
var ValidStabilities = map[string]bool{
	"stable":   true,
	"volatile": true,
}

// Checkpoint declares prerequisites provided at the start of a chapter.
type Checkpoint struct {
	Provides []string `json:"provides,omitempty"`
}

// Box represents an element bounding box in CSS pixels.
type Box struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Viewport represents browser viewport dimensions in CSS pixels.
type Viewport struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Inputs stores hashed dependencies recorded for a screen.
type Inputs struct {
	Files map[string]string `json:"files"`
	Facts map[string]string `json:"facts"`
	Env   string            `json:"env"`
}

// Screen represents one entry in manifest.json.
type Screen struct {
	ID           string          `json:"id"`
	Chapter      any             `json:"chapter,omitempty"`
	ChapterTitle string          `json:"chapterTitle,omitempty"`
	Caption      string          `json:"caption,omitempty"`
	Kind         string          `json:"kind,omitempty"`
	Parent       string          `json:"parent,omitempty"`
	Capture      string          `json:"capture,omitempty"`
	Stability    string          `json:"stability,omitempty"`
	VolatileBy   []string        `json:"volatileBy,omitempty"`
	Checkpoint   string          `json:"checkpoint,omitempty"`
	Entry        string          `json:"entry,omitempty"`
	Chain        string          `json:"chain,omitempty"`
	Needs        []string        `json:"needs,omitempty"`
	Makes        []string        `json:"makes,omitempty"`
	DerivedFrom  []string        `json:"derivedFrom,omitempty"`
	Story        string          `json:"story,omitempty"`
	Desc         string          `json:"desc,omitempty"`
	ManualReason string          `json:"manualReason,omitempty"`
	Warn         string          `json:"warn,omitempty"`
	TextHash     string          `json:"textHash,omitempty"`
	Viewport     *Viewport       `json:"viewport,omitempty"`
	Boxes        map[string]Box  `json:"boxes,omitempty"`
	Inputs       *Inputs         `json:"inputs,omitempty"`
	RecordedAt   string          `json:"recordedAt,omitempty"`
}

// ChapterString returns the chapter identifier normalized as a string.
func (s Screen) ChapterString() string {
	if s.Chapter == nil {
		return "?"
	}
	switch v := s.Chapter.(type) {
	case float64:
		if v == float64(int(v)) {
			return fmt.Sprintf("%d", int(v))
		}
		return fmt.Sprintf("%v", v)
	case int:
		return fmt.Sprintf("%d", v)
	case string:
		if v == "" {
			return "?"
		}
		return v
	default:
		return fmt.Sprintf("%v", v)
	}
}

// EffectiveKind returns the screen kind, defaulting to "main" when omitted.
func (s Screen) EffectiveKind() string {
	if s.Kind == "" {
		return "main"
	}
	return s.Kind
}

// EffectiveStability returns the screen stability, defaulting to "stable" when omitted.
func (s Screen) EffectiveStability() string {
	if s.Stability == "" {
		return "stable"
	}
	return s.Stability
}

// Manifest is the root structure of docs/ui-inventory/manifest.json.
type Manifest struct {
	Version     int                   `json:"version"`
	Title       string                `json:"title,omitempty"`
	Checkpoints map[string]Checkpoint `json:"checkpoints"`
	Screens     []Screen              `json:"screens"`
}

// MetaFile represents screens/<id>.meta.json produced by shoot() or writeMarks().
type MetaFile struct {
	ID       string         `json:"id"`
	TextHash string         `json:"textHash"`
	Viewport *Viewport      `json:"viewport,omitempty"`
	Boxes    map[string]Box `json:"boxes,omitempty"`
}

// Load reads and decodes manifest.json from disk.
func Load(path string) (*Manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("找不到 %s；先在步驟 2 建立 manifest.json：%w", path, err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("manifest.json 不是合法的 JSON：%w", err)
	}
	if m.Version == 0 {
		m.Version = 1
	}
	if m.Checkpoints == nil {
		m.Checkpoints = map[string]Checkpoint{}
	}
	if m.Screens == nil {
		m.Screens = []Screen{}
	}
	return &m, nil
}

// Save writes manifest.json in pretty UTF-8 JSON without HTML escaping.
func Save(path string, m *Manifest) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf []byte
	encBuf := &jsonBuffer{}
	enc := json.NewEncoder(encBuf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return err
	}
	buf = encBuf.bytes
	return os.WriteFile(path, buf, 0o644)
}

type jsonBuffer struct {
	bytes []byte
}

func (b *jsonBuffer) Write(p []byte) (int, error) {
	b.bytes = append(b.bytes, p...)
	return len(p), nil
}

// LoadFacts reads facts.json if present; returns an empty map if absent.
func LoadFacts(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{}, nil
		}
		return nil, err
	}
	var f map[string]any
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("facts.json 不是合法的 JSON：%w", err)
	}
	if f == nil {
		return map[string]any{}, nil
	}
	return f, nil
}
