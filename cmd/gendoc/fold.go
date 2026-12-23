package main

import (
	"regexp"
	"sort"
	"strings"
)

type link struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// fold is a closed part of a list: some entries and further folds
type fold struct {
	Title string
	Count int
	Folds []fold
	Items []link
}

const (
	// a family of names this large folds by the word before its separator
	wordFamily = 8
	// names without a separator fold by their first letters only when many
	// share them, as the pages of perl do
	stemFamily = 20
	stemLen    = 4
	// a list this short needs no folding
	shortList = 60
)

var trailingVersion = regexp.MustCompile(`[0-9.]+$`)

// word is what a family of names has in common: perl-foo and perl-bar, py3-x,
// lua5.4-y, EVP_z. a module name, Foo::Bar, belongs to the modules
func word(name string) string {
	if strings.Contains(name, "::") {
		return "modules::"
	}
	i := strings.IndexAny(name, "-_")
	if i <= 0 {
		return ""
	}
	return trailingVersion.ReplaceAllString(strings.ToLower(name[:i]), "") + name[i:i+1]
}

func stem(name string) string {
	if len(name) < stemLen {
		return ""
	}
	return strings.ToLower(name[:stemLen]) + "..."
}

// foldFamilies groups the large families of a list and leaves the rest loose
func foldFamilies(items []link) ([]fold, []link) {
	if len(items) <= shortList {
		return nil, items
	}
	var folds []fold
	for _, by := range []struct {
		key func(string) string
		min int
	}{{word, wordFamily}, {stem, stemFamily}} {
		families := map[string][]link{}
		for _, it := range items {
			families[by.key(it.Name)] = append(families[by.key(it.Name)], it)
		}
		var loose []link
		for _, it := range items {
			if k := by.key(it.Name); k == "" || len(families[k]) < by.min {
				loose = append(loose, it)
			}
		}
		for k, family := range families {
			if k != "" && len(family) >= by.min {
				folds = append(folds, fold{Title: k, Count: len(family), Items: family})
			}
		}
		items = loose
	}
	sort.Slice(folds, func(i, j int) bool { return folds[i].Title < folds[j].Title })
	return folds, items
}

var sectionNames = map[string]string{
	"1": "commands", "2": "system calls", "3": "library functions", "4": "devices and drivers",
	"5": "file formats", "6": "games", "7": "conventions and protocols", "8": "administration", "9": "kernel interfaces",
}

// foldSections folds the pages of a manual by the first digit of the section,
// and inside each by family
func foldSections(pages []link, section func(int) string) []fold {
	bySection := map[string][]link{}
	for i, l := range pages {
		s := section(i)
		if s != "" {
			s = s[:1]
		}
		bySection[s] = append(bySection[s], l)
	}
	var out []fold
	for s, items := range bySection {
		f := fold{Title: strings.TrimSpace("section " + s + " " + sectionNames[s]), Count: len(items)}
		f.Folds, f.Items = foldFamilies(items)
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out
}
