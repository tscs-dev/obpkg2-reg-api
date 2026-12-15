package Utility

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// DescTplCache is the global description template cache, initialized at startup.
var DescTplCache *TemplateCache

type TemplateCache struct {
	dir     string
	mu      sync.RWMutex
	entries map[string]string
}

// InitDescriptionTemplateCache creates the global template cache and loads all files.
// If dir is empty, LoadTemplate always returns "".
func InitDescriptionTemplateCache(dir string) {
	DescTplCache = &TemplateCache{
		dir:     dir,
		entries: make(map[string]string),
	}
	DescTplCache.readAll()
}

// LoadTemplate loads a template with language fallback.
// Fallback chain: {base}.{lang}.html -> {base}.{parent}.html -> {base}.en.html -> {base}.default.html
func (tc *TemplateCache) LoadTemplate(baseName, lang string) string {
	if tc == nil || tc.dir == "" {
		return ""
	}
	tc.mu.RLock()
	defer tc.mu.RUnlock()
	for _, filename := range buildFallbackChain(baseName, lang) {
		if content, ok := tc.entries[filename]; ok {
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

func (tc *TemplateCache) readAll() {
	if tc.dir == "" {
		return
	}
	entries, err := os.ReadDir(tc.dir)
	if err != nil {
		log.Printf("DescriptionTemplate: failed to read dir %s: %v", tc.dir, err)
		return
	}
	tc.mu.Lock()
	defer tc.mu.Unlock()
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(tc.dir, entry.Name()))
		if err != nil {
			log.Printf("DescriptionTemplate: failed to read %s: %v", entry.Name(), err)
			continue
		}
		tc.entries[entry.Name()] = string(data)
	}
}

// Reload clears the cache and re-reads all files from disk.
func (tc *TemplateCache) Reload() {
	if tc == nil {
		return
	}
	tc.mu.Lock()
	tc.entries = make(map[string]string)
	tc.mu.Unlock()
	tc.readAll()
	log.Println("DescriptionTemplate cache reloaded")
}
