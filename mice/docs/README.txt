|-------------------------------|     __  ___________________   q-p
| MICE                          |    /  |/  /  _/ ____/ ____/  /   \
|-------------------------------|   / /|_/ // // /   / __/    (     )
| A ports tree and C tools that |  / /  / // // /___/ /___     `-(-'
| build a Unix-like system.     | /_/  /_/___/\____/_____/       ) hjw
|-------------------------------|
=~=~=~=~=~=~=~=~=~=~=~=~=~=~=~=~=

MICE is a ports tree and a set of C tools that build, package, install, and
assemble a Unix-like system into a rootfs or a bootable image. The base system
is the Linux kernel (FreeBSD's is the second, docs/PORTABILITY.txt), pmusl (a fork of musl), the
ARUU utilities, and the rats init, each built from a recipe here. The tools run as an ordinary user and write into a
directory you choose, so a rootfs builds without touching the host root. Only
'sysinst' writes to a disk.

=== TOOLS
=========

- 'dtr' builds one port: fetch, extract, build, package, install.
- 'spc' installs, removes, and queries packages, and builds a rootfs from a
  package list.
- 'nac' runs a command in an unprivileged user and mount namespace.
- 'mkiso' assembles a kernel, limine, and a rootfs into a bootable ISO.
- 'mkimg' does the same as a raw GPT disk image.
- 'sysinst' partitions a disk, installs packages, and configures the result.

=== REPOSITORY LAYOUT
=====================

- 'ports/' the recipe tree, one directory a package, in categories named as T2 SDE's repositories are, plus 'wlde/' for
  WLDE and what is made for it. The format of a port is ports/README.md. 'ports/pkgtools/' holds dtr, spc, libpkg and
  libdmake. Submodules: 'ports/base/aruu/src/' (ARUU), 'ports/wlde/wlde/src/' (WLDE), 'ports/wlde/ndraw/src/' (its
  drawing library), 'ports/develop/shinobi/src/', 'ports/wayland/neuwld/src/' and 'ports/wayland/neuswc/src/'.
- 'cmd/' mkiso, mkimg, nac, sysinst and the live image's scripts, one directory per tool. dtr and spc live under
  'ports/pkgtools/', not here.
- 'shared/' 'bootmedia.c' and its backends, used by both image builders, plus 'mice_paths.h' and 'config.h'.
- 'kernel/' what differs by kernel for a system (vars, base, package lists); 'systems/' 'cli' for console boot media and
  'wlde' for boot media with the WLDE desktop (the grammar is docs/DECL.txt). A disk install takes either, and sysinst
  adds the toolchain ('cmd/sysinst/scripts/toolchain'), so every installed system can rebuild and upgrade itself.
- 'overlays/' 'bootstrap/devel/llvm', a recipe overlay for a rootfs that has no compiler yet.
- 'scripts/' 'genconfig.sh', which turns 'build.cfg' into 'result/scripts/mk/config.set', 'config.kv' and 'features.h',
  and the scripts of docs/WORKFLOW.txt and docs/BUILDING.txt.
- 'Makefile' compiles ninqu, then forwards each target to it. 'ninqu.rules' holds targets, outputs, dependencies and
  commands.
- 'result/' build output. Ignored by git and safe to delete.

=== HOW THE BUILD WORKS
=======================

The Makefile is a bootstrap shim, not the build system. It compiles
'ninqu', ARUU's build tool, from 'ports/base/aruu/src/', then passes the
target to it. 'ninqu' reads 'ninqu.rules', an s-expression file naming each
target's outputs, dependencies, and command.

Every output lands under 'result/', mirroring the source path that produced
it: 'cmd/nac/main.c' becomes 'result/cmd/nac/main.o', and
'ports/pkgtools/dtr/' produces 'result/ports/pkgtools/dtr/dtr'. The source
tree never holds build output. 'make clean' removes what the build made under
'result/' and keeps 'rootfs', 'store', 'pool', 'images', 'imgwork' and
'alpine', which take hours to make again.

'build.cfg' is the file to edit for configuration. 'scripts/genconfig.sh'
generates the rest under 'result/scripts/mk/'.

=== BUILDING
============

make [TARGET]

Options:
  all => dtr, spc, nac, mkiso, mkimg, sysinst
  clean => remove what the build made under 'result/', not rootfs, store,
           pool, images, imgwork or alpine
  man => the mdoc and text man pages
  test => the libpkg, ccwrap, bootmedia, and kernel target tests

'make man' needs a Go toolchain, because mkman is Go source from the ARUU
submodule. Everything else needs a C99 compiler and 'ar'. The tools link
statically, so the host needs a libc that supports it.

'docs/BUILDING.txt' covers the full sequence from a clean checkout to a booting
image.

=== FILESYSTEM LAYOUT
=====================

There is no split '/usr' and no '/sbin'. Where every file lives, and what a package may not do, is docs/LAYOUT.txt.

=== INIT AND SERVICES
=====================

'origo' is pid 1 and 'serva' supervises services. Each service is a
directory under '/etc/ssv/<stage>/<name>' with an executable 'run'. An empty
file in 'need/<name>' is a hard dependency: serva starts the service only
while that dependency runs, and stops it when the dependency goes away.
'after/<name>' is a soft ordering hint. 'down' disables a service at boot.

'svc -s' lists every service with its enabled and running state. 'svc -u'
and 'svc -d' start and stop now, while 'svc -e' and 'svc -x' enable and
disable at boot. The four states are therefore independent: a service can
be enabled and stopped, or disabled but started once for inspection.

aruu ships the default network pair. 'iface' stays running
only while a wired interface has carrier, and 'dhcp' has a hard dependency
on it, so a link appearing starts DHCP and a link disappearing stops it.
Both are enabled by default.

=== PEOPLE AND RIGHTS
=====================

A right is a group named for what it grants: 'network' (links and wifi),
'drives' (mounting removable drives), 'accounts' (people, their passwords
and rights), 'superuser' (root in a terminal through doas or su). The
'filesystem' package defines them with the device groups. The installer makes people
with aruu's 'useradd', giving the first one every right and later ones
'network' and 'drives'. 'su', 'passwd' and 'doas' are setuid. WLDE's
programs use its own 'wlde-as' instead.

=== PACKAGES
============

Archives are content-hashed, and a remote's manifest can be signed ('spc index --key', docs/BUILDING.txt, "Updates,
remotes and USE flags"): spc believes a remote with a public key only when its manifest verifies.

The split of responsibilities is deliberate: 'dtr' builds and queries the ports tree, and 'spc' owns every operation on an
installed system. Asking 'dtr' to remove or list installed packages is an unknown command, not a second implementation
that can drift from spc.

File conflicts during install are never silently resolved. spc reports every colliding path and then follows its policy:
'ask' on a terminal, 'replace' with --conflict replace (or SPC_CONFLICT=replace), and 'abort' otherwise. Packages that
compete for the same public path declare an alternatives group in their appma ('provides.group'); spc keeps one provider
live at that path and switches it with 'spc alternatives'.

There is no remote binary repository yet. A local store or cache can supply prebuilt archives; anything missing is built
from the ports tree. What an image needs on the host and how a clean build gets its first compiler is docs/BUILDING.txt.

=== THE DOCUMENTS
================

  README.txt           what MICE is and where each document is                    anyone
  docs/GOALS.txt       what MICE is, its aims, and how each is pursued             everyone, first
  docs/BUILDING.txt    from a checkout to a booting image, qemu, updates, USE      whoever builds MICE
  docs/WORKFLOW.txt    the order of a change, its checks, the release              whoever changes MICE
  docs/LAYOUT.txt      where files live on a running system                        packagers, image checks
  docs/DECL.txt        the declaration grammar of systems and manifests            authors of a system
  ports/README.md      the format of a port and a porter's know-how                porters
  docs/DESIGN.txt      how the tools are built and why: libpkg, dtr, spc, nac,     whoever changes the tools
                       ccwrap, the stages, images, rats
  docs/TARGETS.txt     the design of systems, kernels, flags, layers, cross        whoever changes dtr or spc
  docs/PORTABILITY.txt one system on every kernel: rules, layers, each kernel      anyone writing a backend
  docs/LIBC.txt        pmusl: rules, kernel layer, FreeBSD, armalloc       the fork's maintainers
  docs/CONFIGURATIONS.txt
                       every use case, build and run time setting to keep  whoever changes any project
                       working
  docs/TODO.txt        the one list of open work                                   whoever picks the next item

=== LICENCE
===========

ISC. Copyright (c) 2026 xplshn. ARUU is a separate project with its own
licence; read the 'LICENSE' file in its tree.

=== CONTRIBUTING
================

Issues and pull requests are welcome.
