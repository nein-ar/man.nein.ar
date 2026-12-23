package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

// a dump url may name a local directory as file:///path, for trying the
// generator on a few rows
var client = func() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.RegisterProtocol("file", http.NewFileTransport(http.Dir("/")))
	return &http.Client{Transport: t}
}()

func get(url string) (io.ReadCloser, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return resp.Body, nil
}

func dumpDate(dump string) (string, error) {
	body, err := get(dump + "/current")
	if err != nil {
		return "", err
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	return strings.TrimSpace(string(data)), err
}

// rows calls fn with the fields of every row of a table of the dump, which is
// streamed through zstd and never kept on disk
func rows(url string, want int, fn func(f []string)) error {
	body, err := get(url)
	if err != nil {
		return err
	}
	defer body.Close()
	cmd := exec.Command("zstd", "-dc")
	cmd.Stdin = body
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	r := bufio.NewReaderSize(out, 1<<20)
	for {
		line, err := r.ReadString('\n')
		if line = strings.TrimSuffix(line, "\n"); line != "" {
			if f := strings.Split(line, "\t"); len(f) >= want {
				fn(f)
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			cmd.Process.Kill()
			cmd.Wait()
			return fmt.Errorf("%s: %w", url, err)
		}
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%s: zstd: %w: %s", url, err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// page is one name of one manual, and which text it shows
type page struct {
	System  string
	Pkg     string
	Name    string
	Section string
	Content string // key of the rendered text
	Path    string // where the source file sits in its system
}

type ref struct{ name, section string }

// selectDump reads which pages the releases of the configured systems hold
func selectDump(cfg *config, date string) ([]page, error) {
	table := func(name string) string { return cfg.Dump + "/" + date + "/" + name + ".tsv.zst" }
	byRelease := map[string]system{}
	for _, s := range cfg.Systems {
		if s.Release != "" {
			byRelease[s.Release] = s
		}
	}
	systems := map[string]system{} // by system id of the dump
	err := rows(table("systems"), 4, func(f []string) {
		if s, ok := byRelease[f[3]]; ok {
			systems[f[0]] = s
		}
	})
	if err != nil {
		return nil, err
	}
	if len(systems) != len(byRelease) {
		return nil, fmt.Errorf("the dump has %d of the %d configured releases", len(systems), len(byRelease))
	}

	type pkg struct {
		name string
		sys  system
	}
	packages := map[string]pkg{}
	err = rows(table("packages"), 4, func(f []string) {
		if s, ok := systems[f[1]]; ok && f[3] != "t" && strings.HasPrefix(f[2], s.Packages) {
			packages[f[0]] = pkg{f[2], s}
		}
	})
	if err != nil {
		return nil, err
	}

	type version struct{ id, released string }
	latest := map[string]version{} // by package
	err = rows(table("package_versions"), 4, func(f []string) {
		if _, ok := packages[f[1]]; ok && f[3] > latest[f[1]].released {
			latest[f[1]] = version{f[0], f[3]}
		}
	})
	if err != nil {
		return nil, err
	}
	versions := map[string]pkg{}
	for id, v := range latest {
		versions[v.id] = packages[id]
	}

	mans := map[string]ref{}
	if err := rows(table("mans"), 3, func(f []string) { mans[f[0]] = ref{f[1], f[2]} }); err != nil {
		return nil, err
	}
	// pages without a locale are english ones, as manned.org takes them
	locales := map[string]bool{"0": true}
	err = rows(table("locales"), 2, func(f []string) {
		for _, want := range cfg.Locales {
			if f[1] == want {
				locales[f[0]] = true
			}
		}
	})
	if err != nil {
		return nil, err
	}

	var pages []page
	err = rows(table("files"), 7, func(f []string) {
		p, ok := versions[f[0]]
		if !ok || !locales[f[4]] {
			return
		}
		m, ok := mans[f[1]]
		if !ok {
			return
		}
		pages = append(pages, page{System: p.sys.ID, Pkg: p.name, Name: m.name, Section: m.section, Content: f[2], Path: f[6]})
	})
	sort.Slice(pages, func(i, j int) bool { return less(&pages[i], &pages[j]) })
	return pages, err
}

// less orders pages so that of two files of one name the one to show comes
// first: a page of one machine lies deeper, and amd64 is the machine shown
func less(a, b *page) bool {
	ka, kb := a.System+"\x00"+a.Pkg+"\x00"+a.Name+"\x00"+a.Section, b.System+"\x00"+b.Pkg+"\x00"+b.Name+"\x00"+b.Section
	if ka != kb {
		return ka < kb
	}
	da, db := strings.Count(a.Path, "/"), strings.Count(b.Path, "/")
	if da != db {
		return da < db
	}
	amd := func(p string) bool { return strings.Contains(p, "/amd64/") || strings.Contains(p, "/x86") }
	if amd(a.Path) != amd(b.Path) {
		return amd(a.Path)
	}
	return a.Path < b.Path
}

// copyText decodes one field of the dump, which is written in the text format
// of the database copy command: newlines, tabs and backslashes come escaped
func copyText(field string) string {
	if !strings.Contains(field, `\`) {
		return field
	}
	var b strings.Builder
	b.Grow(len(field))
	for i := 0; i < len(field); i++ {
		c := field[i]
		if c != '\\' || i+1 == len(field) {
			b.WriteByte(c)
			continue
		}
		i++
		switch field[i] {
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'v':
			b.WriteByte('\v')
		default:
			b.WriteByte(field[i])
		}
	}
	return b.String()
}

// sources gives fn the roff of every wanted content, reading the contents
// table only when there is one
func sources(cfg *config, date string, want map[string]bool, fn func(id, roff string)) error {
	left := 0
	for id := range want {
		if _, err := strconv.Atoi(id); err == nil {
			left++
		}
	}
	if left == 0 {
		return nil
	}
	return rows(cfg.Dump+"/"+date+"/contents.tsv.zst", 3, func(f []string) {
		if want[f[0]] {
			fn(f[0], copyText(f[2]))
		}
	})
}
