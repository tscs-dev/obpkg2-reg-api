package Utility

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// DescTplCache is the global description template cache, initialized at startup.
var DescTplCache *TemplateCache

type TemplateCache struct {
	dir     string
	mu      sync.RWMutex
	entries map[string]*templateEntry
}

type templateEntry struct {
	content string
	mtime   time.Time
}

// InitDescriptionTemplateCache creates the global template cache.
// If dir is empty, LoadTemplate always returns "".
func InitDescriptionTemplateCache(dir string) {
	DescTplCache = &TemplateCache{
		dir:     dir,
		entries: make(map[string]*templateEntry),
	}
}

// LoadTemplate loads a template with language fallback.
// Fallback chain: {base}.{lang}.html -> {base}.{parent}.html -> {base}.en.html -> {base}.default.html
func (tc *TemplateCache) LoadTemplate(baseName, lang string) string {
	if tc == nil || tc.dir == "" {
		return ""
	}
	for _, filename := range buildFallbackChain(baseName, lang) {
		if content := tc.loadFile(filename); content != "" {
			return content
		}
	}
	return ""
}

func buildFallbackChain(baseName, lang string) []string {
	var chain []string
	if lang != "" {
		chain = append(chain, baseName+"."+lang+".html")
		if idx := strings.IndexAny(lang, "-_"); idx > 0 {
			chain = append(chain, baseName+"."+lang[:idx]+".html")
		}
	}
	chain = append(chain, baseName+".en.html", baseName+".default.html")
	return chain
}

func (tc *TemplateCache) loadFile(filename string) string {
	fullPath := filepath.Join(tc.dir, filename)

	info, err := os.Stat(fullPath)
	if err != nil {
		return ""
	}
	mtime := info.ModTime()

	tc.mu.RLock()
	entry, exists := tc.entries[filename]
	tc.mu.RUnlock()

	if exists && entry.mtime.Equal(mtime) {
		return entry.content
	}

	data, err := os.ReadFile(fullPath)
	if err != nil {
		return ""
	}

	content := string(data)
	tc.mu.Lock()
	tc.entries[filename] = &templateEntry{content: content, mtime: mtime}
	tc.mu.Unlock()
	return content
}
