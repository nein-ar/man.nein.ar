# MICE ports tree

The format of a port and what a porter needs to know, for whoever writes or fixes a recipe.

0. overview
	- build recipes and the recipe system, in pure POSIX sh. The 'dtr' and 'spc'
	  tools build and install these ports. Everything is statically linked.
	  Only decent software goes in this repo, with some exceptions.

	- A port lives at ports/<category>/<name>, the category being what it is for. A
	  language is not a category: its interpreter or compiler is in develop, and a
	  program written in it goes where its job puts it. x11 holds only what is for
	  X11 environments alone, and x86 only what means nothing off x86.

1. scripts
A port script (ndmake.sh) defines its metadata at the top:
	- **name** - package name
	- **version** - package version
	- **release** - package release
	- **sources** - upstream git or tarball link, and any patches or other files
	- **ARCHIVE=all** - a package with no program in it, one archive for every machine (docs/TARGETS.txt)
	- **INSTALLS=none** - a package that is its dependencies alone; any other that stages no file fails

The port's appma holds its dependencies, by when they are needed, each saying what
is used of it (library, headers, command or data):

```
deps {
    link {
        libz     = library
        mesa     = library
        mesa.use = gl           # only with the use flag gl
        mesa.release = 3        # release 3 or later of the mesa recipe the tree has
    }
    build {
        samurai = command
    }
    run {
        hwdata = data
    }
}
replaces.wayland = 1            # takes that package's place
provides.yacc = "/bin/yacc"     # an alternatives group
settings.cmdline = "quiet"      # a setting a system may set (docs/DECL.txt), in no hash; needs hooks/settings in the port
```

A `.release` is a positive decimal integer and names a dependency of that scope. It says that the dependency at the
version its recipe has now needs release N or later, or a later version: a recipe asks for it when it uses what
that release added. A release above what the dependency's recipe has is an error naming both recipes, and the
port is left out. The package record keeps it as `name+version-release` in the dependency word (`/ndraw+git-30`),
which dtr plans by (an older installed one is built again first) and spc installs by (it takes an archive that is new
enough, or says it has none). Nothing else is a version constraint: without it a name means presence.

A group may have several providers. spc keeps one live at the path and offers
"spc alternatives set <group> <package>". What a port needs on one kernel alone is a
"deps" file in that kernel's layer, kernel/K/ports/CAT/PORT/deps (TARGETS.txt, "Layers").

Build-time deps are installed first, then link-time deps, then runtime deps.
A build-only package is pruned once every target that needed it has finished.
The order comes from the dependency graph, not from the order a system names them.

The info file (appma) lists the name, version, description, licence, and
upstream link.

Keep auxiliary sources, configs and scripts in `files/`, and patches in
`patches/`. Use port-relative paths in `SOURCE`.

A terminal that sets its own `TERM` installs its terminfo source as
`share/terminfo.d/<package>.info`. libdmake adds the install and remove hooks
that compile everything in that folder into `/share/terminfo.cdb`, so the port
needs no hook of its own.

2. running scripts
Run a recipe with dtr: `dtr mi <package>` makes and installs the port, tracks the
installed files, resolves dependencies, and allows easy removal later. The order of a
change, and building in the stage root, is docs/WORKFLOW.txt.

3. understanding ports
	- The tree is sorted into categories, named as T2 SDE's repositories are: a
	  port T2 has too sits where T2 puts it, and wlde/ is WLDE's own. The category
	  does not affect installation. Each port has an appma with its basic information.

4. contributing
	- A simple port is quick to write. Copy a template from another port and
	  adjust it. libdmake.sh (and libdmake/) builds most packages for you. To do the build
	  yourself, define a build() function. If you plan to contribute ports, read
	  pkgtools/libdmake.sh first. Software that depends on an avoidable poor tool,
	  such as bison, is patched to use a better one, such as byacc.

5. know-how
	- libdmake defaults CC and CXX to the sysroot wrappers, so a `build()` that names
	  clang or cc by itself escapes them. A recipe that calls make gets the target's:
	  write `/usr/bin/make`.
	- dtr caches a local SOURCE directory by its path: a changed directory with the same
	  release is not rebuilt, so remove the distfile. A recipe that seems ignored is a
	  stale `/var/pkg/dtr/cache/index.db` or distfile.
	- Patches go in SOURCE, never applied in `build()`; an in-place edit is idempotent.
	  Recipe CFLAGS replace a project's.
	- shin: `VAR=value` on the command line overrides only variables the makefile assigns.
	- satan takes only `-Dk=v`, `PREFIX=` and `DESTDIR=`, and `sbin_PROGRAMS` must become
	  `bin_PROGRAMS` (there is no sbin).
	- A port in `ports/old` is shadowed by a port of the same name elsewhere.
	- OpenGL is a use flag: `dtr --use gl make --no-deps mesa glfw` (docs/BUILDING.txt,
	  "Updates, remotes and USE flags"). Images are built without it.
	- arm64 builds in an Alpine cross root with a meson cross file, and runs under
	  qemu-aarch64.
	- The wlde package installs WLDE; its greeter is wlde-dm on its own VT.
	- The dtr in the stage root is the stage's own, not the host's (docs/WORKFLOW.txt).

6. what a port makes
	- An archive named NAME+VERSION-RELEASE@TARGET-DIGEST.spc.tzst, TARGET the triple dtr builds for; a repository holds
	  one directory for each target, and spc takes the root's own, then the fat one of its machine, then all.
	  docs/TARGETS.txt, "What an archive is for". A port needs nothing in its recipe for it.

7. other
	- This project was created for Derive Linux. The ports and the dtr helper
	  also work on most Linux distributions, as a secondary package manager, for
	  when you need a static binary or archive. Other distributions may use it
	  freely.
