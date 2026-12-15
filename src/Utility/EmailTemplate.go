package Utility

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/preslavrachev/gomjml/mjml"
)

// EmailTplCache is the global email template cache, initialized at startup.
var EmailTplCache *EmailTemplateCache

type EmailTemplateCache struct {
	dir      string
	mu       sync.RWMutex
	compiled map[string]string // template base name -> compiled HTML
}

// InitEmailTemplateCache creates the email template cache and compiles all MJML files.
// If dir is empty, Render always returns "".
func InitEmailTemplateCache(dir string) {
	EmailTplCache = &EmailTemplateCache{
		dir:      dir,
		compiled: make(map[string]string),
	}
	EmailTplCache.readAll()
}

func (c *EmailTemplateCache) readAll() {
	if c.dir == "" {
		return
	}
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		log.Printf("EmailTemplate: failed to read dir %s: %v", c.dir, err)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".mjml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(c.dir, entry.Name()))
		if err != nil {
			log.Printf("EmailTemplate: failed to read %s: %v", entry.Name(), err)
			continue
		}
		html, err := mjml.Render(string(data))
		if err != nil {
			log.Printf("EmailTemplate: failed to compile %s: %v", entry.Name(), err)
			continue
		}
		baseName := strings.TrimSuffix(entry.Name(), ".mjml")
		c.compiled[baseName] = html
		log.Printf("EmailTemplate: compiled %s", entry.Name())
	}
}

// Reload clears the cache and re-compiles all MJML files from disk.
func (c *EmailTemplateCache) Reload() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.compiled = make(map[string]string)
	c.mu.Unlock()
	c.readAll()
	log.Println("EmailTemplate cache reloaded")
}

// Render returns compiled HTML for the given template name with placeholders replaced.
// Returns empty string if the template is not found.
func (c *EmailTemplateCache) Render(name string, replacements map[string]string) string {
	if c == nil || c.dir == "" {
		return ""
	}
	c.mu.RLock()
	html, ok := c.compiled[name]
	c.mu.RUnlock()
	if !ok {
		log.Printf("EmailTemplate: template %q not found", name)
		return ""
	}
	for placeholder, value := range replacements {
		html = strings.ReplaceAll(html, placeholder, value)
	}
	return html
}
