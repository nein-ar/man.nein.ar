// gendoc builds man.nein.ar: the documents of MICE, its manual, and the manual
// pages of other systems from the database dump of manned.org
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/nein-ar/dejot/ssg"
	"github.com/nein-ar/quixotist"
)

func hashString(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:12])
}

func main() {
	config := flag.String("config", "config.toml", "settings of the site")
	flag.Parse()
	if err := run(*config); err != nil {
		fmt.Fprintln(os.Stderr, "gendoc:", err)
		os.Exit(1)
	}
}

// selection keeps which pages a dump holds, so that an unchanged one is not
// read again
func selection(cfg *config, cacheDir string) (string, []page, error) {
	date, err := dumpDate(cfg.Dump)
	if err != nil {
		return "", nil, err
	}
	asked, err := json.Marshal([]any{cfg.Systems, cfg.Locales})
	if err != nil {
		return "", nil, err
	}
	file := filepath.Join(cacheDir, "pages-"+date+"-"+hashString(asked)+".json")
	var pages []page
	if data, err := os.ReadFile(file); err == nil {
		return date, pages, json.Unmarshal(data, &pages)
	}
	fmt.Println("gendoc: reading the dump of", date)
	if pages, err = selectDump(cfg, date); err != nil {
		return "", nil, err
	}
	data, err := json.Marshal(pages)
	if err != nil {
		return "", nil, err
	}
	return date, pages, os.WriteFile(file, data, 0o644)
}

// collect renders every text the site shows and returns its pages
func collect(cfg *config, cacheDir string) (string, []page, rendered, error) {
	cache := rendered{filepath.Join(cacheDir, "man")}
	empty := filepath.Join(cacheDir, "empty")
	for _, dir := range []string{cache.dir, empty} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", nil, cache, err
		}
	}
	date, pages, err := selection(cfg, cacheDir)
	if err != nil {
		return "", nil, cache, err
	}
	want := map[string]bool{}
	for _, p := range pages {
		if !cache.has(p.Content) {
			want[p.Content] = true
		}
	}
	fmt.Printf("gendoc: %d names, %d texts to render\n", len(pages), len(want))
	r := newRenderer(cache, empty)
	err = sources(cfg, date, want, func(id, roff string) { r.jobs <- job{id, roff} })
	if err == nil {
		for _, s := range cfg.Systems {
			if s.Dir == "" {
				continue
			}
			var local []page
			if local, err = localPages(s, r); err != nil {
				break
			}
			pages = append(pages, local...)
		}
	}
	failed := r.wait()
	for _, f := range failed {
		fmt.Fprintln(os.Stderr, "gendoc: not rendered:", f)
	}
	return date, pages, cache, err
}

type docSection struct {
	Name string
	Docs []*document
}

// slugOf names the page of a document by its file, or by its directory when
// the file is the readme of one
func slugOf(file string) string {
	name := strings.ToLower(strings.TrimSuffix(path.Base(file), path.Ext(file)))
	if dir := path.Dir(file); name == "readme" && dir != "." {
		return path.Base(dir)
	}
	return name
}

func documents(cfg *config, dir string) ([]docSection, error) {
	refs := map[string]string{}
	for _, g := range cfg.Docs {
		for _, f := range g.Files {
			refs[path.Base(f)] = "/docs/" + slugOf(f) + "/"
		}
	}
	// a readme deeper down must not take the name of the one of the tree
	refs["README.txt"] = "/docs/readme/"
	var out []docSection
	for _, g := range cfg.Docs {
		sec := docSection{Name: g.Name}
		for _, f := range g.Files {
			text, err := os.ReadFile(filepath.Join(dir, f))
			if err != nil {
				return nil, err
			}
			sec.Docs = append(sec.Docs, parseDocument(slugOf(f), f, string(text), refs))
		}
		out = append(out, sec)
	}
	return out, nil
}

type shelfCard struct {
	ID, Name string
	Count    int
}

func run(configPath string) error {
	cfg, err := loadConfig(configPath)
	if err != nil {
		return err
	}
	site, err := ssg.LoadConfig(configPath)
	if err != nil {
		return err
	}
	if err := quixotist.Setup(site); err != nil {
		return err
	}
	if err := os.MkdirAll(site.CacheDir, 0o755); err != nil {
		return err
	}

	date, pages, cache, err := collect(cfg, site.CacheDir)
	if err != nil {
		return err
	}
	l, err := newLibrary(cfg, cache, pages)
	if err != nil {
		return err
	}
	docs, err := documents(cfg, filepath.Join(site.RootDir, "mice", "docs"))
	if err != nil {
		return err
	}

	s := ssg.New(site)
	l.addManuals(s)
	count := l.addIndexes(s)
	if err := l.addSearch(s); err != nil {
		return err
	}
	var shelves []shelfCard
	for _, sys := range cfg.Systems {
		shelves = append(shelves, shelfCard{sys.ID, sys.Name, count[sys.ID]})
	}
	s.AddData("docs", docs)
	s.AddData("shelves", shelves)
	s.AddData("date", date)
	home := s.NewPage(site.Title, "", pageLayout, ssg.Params{"body": "front"})
	home.Kind, home.Path = ssg.KindHome, "index.html"
	home.Load = func() (string, error) { return "", nil }
	s.AddPage(home)
	for _, sec := range docs {
		for _, d := range sec.Docs {
			p := s.NewPage(d.Title, "", pageLayout, ssg.Params{"body": "doc", "file": d.File, "slug": d.Slug, "toc": d.TOC, "description": d.Lede})
			p.Path = "docs/" + d.Slug + "/index.html"
			p.Content = d.HTML
			p.Version = hashString([]byte(d.HTML))
			p.Load = func() (string, error) { return d.HTML, nil }
			s.AddPage(p)
		}
	}

	res, err := s.Build()
	if err != nil {
		return err
	}
	total, err := checkSize(site.OutputDir, cfg.LimitMB)
	if err != nil {
		return err
	}
	fmt.Printf("gendoc: %d manuals, %d names, %d files written, %d MB in %v\n", len(l.main), len(l.canon), res.Written, total/1e6, res.Duration.Round(1e8))
	return nil
}
