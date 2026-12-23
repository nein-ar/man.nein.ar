package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nein-ar/dejot/ssg"
)

// every page is drawn by one layout, its body param names what is in it
const pageLayout = "page"

// manual is one page of the site: a text, under the name it gives itself, with
// the other names that show it
type manual struct {
	page
	Path    string
	URL     string
	Aliases []*manual
}

type library struct {
	cfg    *config
	cache  rendered
	all    []*manual            // one for every name
	main   []*manual            // those that have the text
	canon  map[*manual]*manual  // every name to the one with the text
	byName map[string][]*manual // by system and name
}

func (l *library) system(id string) system {
	for _, s := range l.cfg.Systems {
		if s.ID == id {
			return s
		}
	}
	return system{}
}

// safeName reports whether a name can be that of a file
func safeName(s string) bool {
	return s != "" && s[0] != '.' && !strings.ContainsAny(s, "/\x00") && len(s) < 200
}

func pathURL(p string) string { return (&url.URL{Path: "/" + p}).EscapedPath() }

func newLibrary(cfg *config, cache rendered, pages []page) (*library, error) {
	l := &library{cfg: cfg, cache: cache, canon: map[*manual]*manual{}, byName: map[string][]*manual{}}
	taken := map[string]bool{}
	texts := map[string][]*manual{} // names by system and text
	var order []string
	for _, p := range pages {
		if !safeName(p.Name) || !safeName(p.Section) || (p.Pkg != "" && !safeName(p.Pkg)) || !cache.has(p.Content) {
			continue
		}
		dir := p.System
		if l.system(p.System).ByPkg {
			dir += "/" + p.Pkg
		} else {
			p.Pkg = ""
		}
		m := &manual{page: p, Path: dir + "/" + p.Name + "." + p.Section + ".html"}
		// of several files of one name the first is shown
		if taken[m.Path] {
			continue
		}
		taken[m.Path] = true
		m.URL = pathURL(m.Path)
		l.all = append(l.all, m)
		key := p.System + " " + p.Name
		l.byName[key] = append(l.byName[key], m)
		text := p.System + " " + p.Content
		if texts[text] == nil {
			order = append(order, text)
		}
		texts[text] = append(texts[text], m)
	}

	var aliases [][]*manual // names whose text only includes another
	for _, text := range order {
		names := texts[text]
		body, err := cache.read(names[0].Content)
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(body, soMark) {
			aliases = append(aliases, names)
			continue
		}
		if body == "" {
			continue
		}
		own := calls(body)
		first := names[0]
		for _, m := range names {
			if strings.ToLower(m.Name) == own {
				first = m
				break
			}
		}
		l.main = append(l.main, first)
		for _, m := range names {
			l.canon[m] = first
			if m != first {
				first.Aliases = append(first.Aliases, m)
			}
		}
	}
	for _, names := range aliases {
		body, err := cache.read(names[0].Content)
		if err != nil {
			return nil, err
		}
		name, section, _ := strings.Cut(strings.TrimPrefix(body, soMark), " ")
		for _, m := range names {
			if target := l.find(m.System, m.Pkg, name, section); target != nil && l.canon[target] != nil {
				l.canon[m] = l.canon[target]
				l.canon[m].Aliases = append(l.canon[m].Aliases, m)
			}
		}
	}
	return l, nil
}

// find gives the page of a system that a reference from a package means: the
// same section before a near one such as 3pm for 3, the same package first
func (l *library) find(system, pkg, name, section string) *manual {
	var best *manual
	score := 0
	for _, m := range l.byName[system+" "+name] {
		s := 0
		switch {
		case m.Section == section:
			s = 4
		case section != "" && strings.HasPrefix(m.Section, section[:1]):
			s = 2
		default:
			continue
		}
		if m.Pkg == pkg {
			s++
		}
		if s > score {
			best, score = m, s
		}
	}
	return best
}

func (l *library) resolve(from *manual) func(string, string) string {
	return func(name, section string) string {
		m := l.find(from.System, from.Pkg, name, section)
		if m == nil || l.canon[m] == nil || l.canon[m] == from {
			return ""
		}
		return l.canon[m].URL
	}
}

// elsewhere lists the other systems that have a page of the same name
func (l *library) elsewhere(of *manual) []link {
	var out []link
	for _, s := range l.cfg.Systems {
		if s.ID == of.System {
			continue
		}
		if m := l.find(s.ID, "", of.Name, of.Section); m != nil && l.canon[m] != nil {
			out = append(out, link{s.ID, l.canon[m].URL})
		}
	}
	return out
}

func (l *library) addManuals(s *ssg.Site) {
	for _, m := range l.main {
		p := s.NewPage(m.Name+"("+m.Section+")", "", pageLayout, ssg.Params{
			"body":   "man",
			"system": link{l.system(m.System).Name, "/" + m.System + "/"},
			"pkg":    m.Pkg, "pkgURL": pathURL(m.System+"/"+m.Pkg) + "/",
			"names": aliasNames(m), "elsewhere": l.elsewhere(m),
		})
		p.Path = m.Path
		p.URL = m.URL
		p.Version = m.Content
		p.Load = func() (string, error) {
			body, err := l.cache.read(m.Content)
			if err != nil {
				return "", err
			}
			return linkRefs(body, l.resolve(m)), nil
		}
		s.AddPage(p)
		// the other names lead here
		for _, a := range m.Aliases {
			to := html.EscapeString(m.URL)
			s.AddOutput(a.Path, []byte(`<!DOCTYPE html><meta charset="utf-8"><meta http-equiv="refresh" content="0;url=`+to+`"><link rel="canonical" href="`+to+`"><a href="`+to+`">`+html.EscapeString(m.Name)+`</a>`))
		}
	}
}

func aliasNames(m *manual) []string {
	seen := map[string]bool{m.Name: true}
	var out []string
	for _, a := range m.Aliases {
		if !seen[a.Name] {
			seen[a.Name] = true
			out = append(out, a.Name)
		}
	}
	return out
}

func listing(s *ssg.Site, title, path string, folds []fold, items []link, params ssg.Params) {
	params["folds"], params["items"] = folds, items
	params["body"] = "listing"
	p := s.NewPage(title, "", pageLayout, params)
	p.Path = path
	sum, _ := json.Marshal([]any{folds, items})
	p.Version = hashString(sum)
	p.Load = func() (string, error) { return "", nil }
	s.AddPage(p)
}

// addIndexes adds the index of every system and, for those that have them, of
// every package; it returns the number of pages of each system
func (l *library) addIndexes(s *ssg.Site) map[string]int {
	count := map[string]int{}
	type shelf struct {
		names    []link
		sections []string
	}
	shelves := map[string]map[string]*shelf{} // by system, then package
	for _, m := range l.all {
		to := l.canon[m]
		if to == nil {
			continue
		}
		count[m.System]++
		if shelves[m.System] == nil {
			shelves[m.System] = map[string]*shelf{}
		}
		sh := shelves[m.System][m.Pkg]
		if sh == nil {
			sh = &shelf{}
			shelves[m.System][m.Pkg] = sh
		}
		sh.names = append(sh.names, link{m.Name, to.URL})
		sh.sections = append(sh.sections, m.Section)
	}
	pages := func(sh *shelf) ([]fold, []link) {
		labelled := make([]link, len(sh.names))
		for i, n := range sh.names {
			labelled[i] = link{n.Name + "(" + sh.sections[i] + ")", n.URL}
		}
		if len(labelled) <= shortList {
			return nil, labelled
		}
		return foldSections(labelled, func(i int) string { return sh.sections[i] }), nil
	}
	for _, sys := range l.cfg.Systems {
		var folds []fold
		var items []link
		if sys.ByPkg {
			var names []string
			for pkg := range shelves[sys.ID] {
				names = append(names, pkg)
			}
			sort.Strings(names)
			var list []link
			for _, pkg := range names {
				sh := shelves[sys.ID][pkg]
				dir := sys.ID + "/" + pkg
				list = append(list, link{pkg, pathURL(dir) + "/"})
				f, i := pages(sh)
				listing(s, pkg, dir+"/index.html", f, i, ssg.Params{"system": link{sys.Name, "/" + sys.ID + "/"}, "note": fmt.Sprintf("%d pages", len(sh.names))})
			}
			folds, items = foldFamilies(list)
		} else if sh := shelves[sys.ID][""]; sh != nil {
			folds, items = pages(sh)
		}
		listing(s, sys.Name, sys.ID+"/index.html", folds, items, ssg.Params{"note": fmt.Sprintf("%d pages", count[sys.ID])})
	}
	return count
}

const searchDir = "search"

// shard is the file of the search index a name is in, by its first letter
func shard(name string) string {
	if c := strings.ToLower(name)[0]; c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
		return string(c)
	}
	return "_"
}

func (l *library) addSearch(s *ssg.Site) error {
	shards := map[string][][4]string{}
	for _, m := range l.all {
		if to := l.canon[m]; to != nil {
			k := shard(m.Name)
			shards[k] = append(shards[k], [4]string{m.Name, m.Section, m.System, to.URL})
		}
	}
	// the search keeps this order among equal matches: that of the settings
	rank := map[string]int{}
	for i, s := range l.cfg.Systems {
		rank[s.ID] = i
	}
	for k, entries := range shards {
		sort.SliceStable(entries, func(i, j int) bool { return rank[entries[i][2]] < rank[entries[j][2]] })
		data, err := json.Marshal(entries)
		if err != nil {
			return err
		}
		s.AddOutput(searchDir+"/"+k+".json", data)
	}
	return nil
}

// checkSize fails a site larger than what its host takes
func checkSize(dir string, limitMB int64) (int64, error) {
	var total int64
	err := filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
		}
		return err
	})
	if err == nil && total > limitMB*1e6 {
		err = fmt.Errorf("the site is %d MB, over the limit of %d MB", total/1e6, limitMB)
	}
	return total, err
}
