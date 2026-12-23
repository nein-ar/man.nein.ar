package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// rendered keeps what mandoc made of each content, in files named by key. a
// change of what mandoc is asked for needs another directory name
type rendered struct{ dir string }

func (r rendered) file(key string) string { return filepath.Join(r.dir, key+".html") }

func (r rendered) has(key string) bool {
	_, err := os.Stat(r.file(key))
	return err == nil
}

func (r rendered) read(key string) (string, error) {
	data, err := os.ReadFile(r.file(key))
	return string(data), err
}

// soOnly matches a source that only includes another page, which makes its
// name an alias of that one
var soOnly = regexp.MustCompile(`^(?:\.\\"[^\n]*\n)*\.so\s+(?:\S*/)?([^/\s]+)\.(\d[^./\s]*)\s*$`)

const soMark = "so:"

// page is one name of one manual, and which text it shows
type page struct {
	System  string
	Name    string
	Section string
	Content string // key of the rendered text
	Path    string // where the source file sits in its system
}

type job struct{ key, roff string }

// renderer runs mandoc over jobs, one worker per processor
type renderer struct {
	cache  rendered
	jobs   chan job
	wg     sync.WaitGroup
	mu     sync.Mutex
	failed []string
}

func newRenderer(cache rendered, emptyDir string) *renderer {
	r := &renderer{cache: cache, jobs: make(chan job, 64)}
	for range runtime.NumCPU() {
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			for j := range r.jobs {
				if err := r.render(j, emptyDir); err != nil {
					r.mu.Lock()
					r.failed = append(r.failed, fmt.Sprintf("%s: %v", j.key, err))
					r.mu.Unlock()
				}
			}
		}()
	}
	return r
}

func (r *renderer) render(j job, emptyDir string) error {
	var out string
	if m := soOnly.FindStringSubmatch(strings.TrimSpace(j.roff)); m != nil {
		out = soMark + m[1] + " " + m[2]
	} else {
		// the source is not ours: it runs in an empty directory, so that an
		// include in it finds nothing to read
		cmd := exec.Command("mandoc", "-Thtml", "-Ofragment,toc,man=%N.%S.html")
		cmd.Dir = emptyDir
		cmd.Stdin = strings.NewReader(j.roff)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil && stdout.Len() == 0 {
			return fmt.Errorf("mandoc: %w: %s", err, strings.TrimSpace(stderr.String()))
		}
		out = safeLinks(stdout.String())
	}
	return os.WriteFile(r.cache.file(j.key), []byte(out), 0o644)
}

func (r *renderer) wait() []string {
	close(r.jobs)
	r.wg.Wait()
	sort.Strings(r.failed)
	return r.failed
}

var href = regexp.MustCompile(`href="([A-Za-z][A-Za-z0-9+.-]*):[^"]*"`)

// safeLinks drops the target of a link whose scheme could run something
func safeLinks(s string) string {
	return href.ReplaceAllStringFunc(s, func(a string) string {
		switch strings.ToLower(href.FindStringSubmatch(a)[1]) {
		case "http", "https", "ftp", "mailto":
			return a
		}
		// a page of a name with a colon, as perl ones have, is a relative link
		if strings.Contains(a, `.html"`) && !strings.Contains(strings.ToLower(a), "script:") && !strings.Contains(strings.ToLower(a), "data:") {
			return a
		}
		return ""
	})
}

var (
	// mdoc pages mark their references, man ones only set the name in bold
	// or italic before the section
	xr    = regexp.MustCompile(`<a class="Xr" href="[^"]*">([^<]*)\(([^<()]+)\)</a>`)
	manXr = regexp.MustCompile(`<(b|i)>([\w.+:\[\]-]+)</(b|i)>\((\d[\w+]*)\)`)
	title = regexp.MustCompile(`<td class="head-ltitle">([^<]*)\(`)
)

// linkRefs points every reference to another page at where it is, and leaves
// plain the ones to pages the site does not hold
func linkRefs(s string, resolve func(name, section string) string) string {
	link := func(name, section, text string) string {
		if url := resolve(html.UnescapeString(name), section); url != "" {
			return `<a class="Xr" href="` + html.EscapeString(url) + `">` + text + `</a>`
		}
		return text
	}
	s = xr.ReplaceAllStringFunc(s, func(a string) string {
		m := xr.FindStringSubmatch(a)
		return link(m[1], m[2], m[1]+"("+m[2]+")")
	})
	return manXr.ReplaceAllStringFunc(s, func(a string) string {
		m := manXr.FindStringSubmatch(a)
		return link(m[2], m[4], "<"+m[1]+">"+m[2]+"</"+m[3]+">("+m[4]+")")
	})
}

// calls is the name a rendered page gives itself
func calls(s string) string {
	if m := title.FindStringSubmatch(s); m != nil {
		return strings.ToLower(html.UnescapeString(m[1]))
	}
	return ""
}

// localPages reads the pages of a directory of sources named name.section
func localPages(s system, r *renderer) ([]page, error) {
	files, err := os.ReadDir(s.Dir)
	if err != nil {
		return nil, err
	}
	var pages []page
	for _, f := range files {
		name, section, ok := cutLast(f.Name(), ".")
		if !ok || f.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.Dir, f.Name()))
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(data)
		key := "l" + hex.EncodeToString(sum[:12])
		if !r.cache.has(key) {
			r.jobs <- job{key, string(data)}
		}
		pages = append(pages, page{System: s.ID, Name: name, Section: section, Content: key, Path: f.Name()})
	}
	return pages, nil
}

func cutLast(s, sep string) (string, string, bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}
