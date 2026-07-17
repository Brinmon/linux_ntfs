// winattr: Linux demo tool to create/set/get Windows NTFS DOS attributes
// (HIDDEN / SYSTEM / READONLY / ARCHIVE) via ntfs-3g xattr system.ntfs_attrib.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"linux_ntfs/internal/ntfsattr"
)


// parseFlags allows either:
//   winattr create --hidden path
//   winattr create path --hidden
// by moving a leading non-flag path to the end before flag.Parse.
func leadingPathToEnd(args []string) []string {
	if len(args) == 0 {
		return args
	}
	if strings.HasPrefix(args[0], "-") {
		return args
	}
	path := args[0]
	rest := args[1:]
	// if any flag exists after path, move path to end
	hasFlag := false
	for _, a := range rest {
		if strings.HasPrefix(a, "-") {
			hasFlag = true
			break
		}
	}
	if !hasFlag {
		return args
	}
	out := make([]string, 0, len(args))
	out = append(out, rest...)
	out = append(out, path)
	return out
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "create":
		cmdCreate(os.Args[2:])
	case "set":
		cmdSet(os.Args[2:])
	case "get":
		cmdGet(os.Args[2:])
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `winattr — set Windows HIDDEN/SYSTEM on Linux NTFS (ntfs-3g)

USAGE:
  winattr create <path> [--hidden] [--system] [--readonly] [-c content]
  winattr set    <path> [--hidden] [--system] [--readonly] [--no-archive] [--keep]
  winattr get    <path>

REQUIREMENTS:
  Path must be on an ntfs-3g mounted NTFS filesystem.
  WSL /mnt/c (9p/drvfs) and ext4 do NOT apply real Windows attributes.

EXAMPLES:
  winattr create --hidden --system -c "demo" /mnt/usb/secret.dll
  winattr create /mnt/usb/secret.dll --hidden --system -c "demo"
  winattr get /mnt/usb/secret.dll
  winattr set --hidden --system /mnt/usb/secret.dll

`)
}

func cmdCreate(args []string) {
	fs := flag.NewFlagSet("create", flag.ExitOnError)
	hidden := fs.Bool("hidden", false, "set FILE_ATTRIBUTE_HIDDEN")
	system := fs.Bool("system", false, "set FILE_ATTRIBUTE_SYSTEM")
	readOnly := fs.Bool("readonly", false, "set FILE_ATTRIBUTE_READONLY")
	content := fs.String("c", "created by winattr demo\n", "file content")
	_ = fs.Parse(leadingPathToEnd(args))
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "create: need exactly one path")
		fs.Usage()
		os.Exit(2)
	}
	path := fs.Arg(0)

	if err := os.WriteFile(path, []byte(*content), 0o644); err != nil {
		fail(err)
	}
	attr, err := ntfsattr.SetFlags(path, *hidden, *system, *readOnly, true, false)
	if err != nil {
		fail(err)
	}
	fmt.Printf("created %s\n", path)
	fmt.Printf("attr    %s\n", attr)
}

func cmdSet(args []string) {
	fs := flag.NewFlagSet("set", flag.ExitOnError)
	hidden := fs.Bool("hidden", false, "set FILE_ATTRIBUTE_HIDDEN")
	system := fs.Bool("system", false, "set FILE_ATTRIBUTE_SYSTEM")
	readOnly := fs.Bool("readonly", false, "set FILE_ATTRIBUTE_READONLY")
	noArchive := fs.Bool("no-archive", false, "do not set ARCHIVE")
	keep := fs.Bool("keep", false, "OR flags into existing attributes")
	_ = fs.Parse(leadingPathToEnd(args))
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "set: need exactly one path")
		fs.Usage()
		os.Exit(2)
	}
	path := fs.Arg(0)
	attr, err := ntfsattr.SetFlags(path, *hidden, *system, *readOnly, !*noArchive, *keep)
	if err != nil {
		fail(err)
	}
	fmt.Printf("%s\n", path)
	fmt.Printf("attr %s\n", attr)
}

func cmdGet(args []string) {
	fs := flag.NewFlagSet("get", flag.ExitOnError)
	_ = fs.Parse(args)
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "get: need exactly one path")
		fs.Usage()
		os.Exit(2)
	}
	path := fs.Arg(0)
	attr, err := ntfsattr.Get(path)
	if err != nil {
		fail(err)
	}
	fmt.Printf("%s\n", path)
	fmt.Printf("raw  0x%08X\n", attr.Raw)
	fmt.Printf("attr %s\n", attr)
	flags := []string{}
	if attr.Hidden {
		flags = append(flags, "H")
	}
	if attr.System {
		flags = append(flags, "S")
	}
	if attr.ReadOnly {
		flags = append(flags, "R")
	}
	if attr.Archive {
		flags = append(flags, "A")
	}
	if len(flags) == 0 {
		flags = append(flags, "-")
	}
	fmt.Printf("flags %s\n", strings.Join(flags, ""))
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}
