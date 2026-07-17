// Package ntfsattr sets/reads Windows DOS file attributes on Linux
// when the path is on an ntfs-3g (or compatible) mount.
//
// The real mapping is the FUSE xattr:
//
//	system.ntfs_attrib       // little-endian uint32
//	system.ntfs_attrib_be    // big-endian uint32 (alternate view)
//
// Values match Windows FILE_ATTRIBUTE_* bits, e.g.:
//
//	READONLY=0x01 HIDDEN=0x02 SYSTEM=0x04 ARCHIVE=0x20
//
// NOTE:
//   - Writing user.DOSATTRIB on WSL /mnt/c (9p/drvfs) does NOT apply real
//     Windows attributes; use a real ntfs-3g mount of an NTFS volume/image.
//   - Plain copy via scp/zip/tar will drop these attributes.
package ntfsattr

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"

	"github.com/pkg/xattr"
)

// Windows FILE_ATTRIBUTE_* bits (subset).
const (
	ReadOnly  uint32 = 0x00000001
	Hidden    uint32 = 0x00000002
	System    uint32 = 0x00000004
	Directory uint32 = 0x00000010
	Archive   uint32 = 0x00000020
	Normal    uint32 = 0x00000080
)

const (
	xattrLE = "system.ntfs_attrib"
	xattrBE = "system.ntfs_attrib_be"
)

// Attr holds decoded DOS attribute flags.
type Attr struct {
	Raw      uint32
	ReadOnly bool
	Hidden   bool
	System   bool
	Archive  bool
	Dir      bool
}

func (a Attr) String() string {
	parts := make([]string, 0, 5)
	if a.ReadOnly {
		parts = append(parts, "READONLY")
	}
	if a.Hidden {
		parts = append(parts, "HIDDEN")
	}
	if a.System {
		parts = append(parts, "SYSTEM")
	}
	if a.Archive {
		parts = append(parts, "ARCHIVE")
	}
	if a.Dir {
		parts = append(parts, "DIRECTORY")
	}
	if len(parts) == 0 {
		return fmt.Sprintf("0x%02X", a.Raw)
	}
	return fmt.Sprintf("0x%02X [%s]", a.Raw, strings.Join(parts, "|"))
}

// Decode converts a raw FILE_ATTRIBUTE mask into Attr.
func Decode(raw uint32) Attr {
	return Attr{
		Raw:      raw,
		ReadOnly: raw&ReadOnly != 0,
		Hidden:   raw&Hidden != 0,
		System:   raw&System != 0,
		Archive:  raw&Archive != 0,
		Dir:      raw&Directory != 0,
	}
}

// Encode builds a raw mask from flags.
func Encode(hidden, system, readOnly, archive bool) uint32 {
	var v uint32
	if readOnly {
		v |= ReadOnly
	}
	if hidden {
		v |= Hidden
	}
	if system {
		v |= System
	}
	if archive {
		v |= Archive
	}
	if v == 0 {
		return Normal
	}
	return v
}

// Get reads DOS attributes from path via system.ntfs_attrib.
func Get(path string) (Attr, error) {
	data, err := xattr.Get(path, xattrLE)
	if err != nil {
		data, err = xattr.Get(path, xattrBE)
		if err != nil {
			return Attr{}, classifyErr(path, "get", err)
		}
		if len(data) != 4 {
			return Attr{}, fmt.Errorf("%s: unexpected %s size %d", path, xattrBE, len(data))
		}
		return Decode(binary.BigEndian.Uint32(data)), nil
	}
	if len(data) != 4 {
		return Attr{}, fmt.Errorf("%s: unexpected %s size %d", path, xattrLE, len(data))
	}
	return Decode(binary.LittleEndian.Uint32(data)), nil
}

// Set writes DOS attributes to path via system.ntfs_attrib (LE uint32).
func Set(path string, raw uint32) error {
	buf := make([]byte, 4)
	binary.LittleEndian.PutUint32(buf, raw)
	if err := xattr.Set(path, xattrLE, buf); err != nil {
		return classifyErr(path, "set", err)
	}
	return nil
}

// SetFlags is a convenience wrapper around Encode+Set.
// If keepExisting is true, OR the new flags into the current mask.
func SetFlags(path string, hidden, system, readOnly, archive, keepExisting bool) (Attr, error) {
	var base uint32
	if keepExisting {
		if cur, err := Get(path); err == nil {
			base = cur.Raw
		}
	} else if cur, err := Get(path); err == nil && cur.Archive {
		// preserve ARCHIVE by default when replacing
		base |= Archive
	}

	add := Encode(hidden, system, readOnly, archive)
	if add == Normal && !hidden && !system && !readOnly && !archive {
		if keepExisting {
			return Decode(Normal), Set(path, Normal)
		}
		raw := base
		if raw == 0 {
			raw = Archive
		}
		raw &^= ReadOnly | Hidden | System
		if raw == 0 {
			raw = Archive
		}
		if err := Set(path, raw); err != nil {
			return Attr{}, err
		}
		return Decode(raw), nil
	}

	raw := base | (add &^ Normal)
	if raw&Archive == 0 && !archive && !keepExisting {
		raw |= Archive
	}
	if err := Set(path, raw); err != nil {
		return Attr{}, err
	}
	return Decode(raw), nil
}

// CreateFile creates a file with content and applies flags.
func CreateFile(path, content string, hidden, system bool) (Attr, error) {
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return Attr{}, err
	}
	return SetFlags(path, hidden, system, false, true, false)
}

func classifyErr(path, op string, err error) error {
	if err == nil {
		return nil
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		// On Linux ENOTSUP and EOPNOTSUPP are the same errno value.
		switch errno {
		case syscall.EOPNOTSUPP:
			return fmt.Errorf("%s %s %s: filesystem does not support %s (need ntfs-3g mount, not ext4/WSL /mnt/c): %w",
				op, xattrLE, path, xattrLE, err)
		case syscall.EPERM, syscall.EACCES:
			return fmt.Errorf("%s %s %s: permission denied: %w", op, xattrLE, path, err)
		}
	}
	return fmt.Errorf("%s %s %s: %w", op, xattrLE, path, err)
}
