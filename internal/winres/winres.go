// Package winres builds the Windows resource objects (.syso files) that give
// spinui.exe an application manifest.
//
// Without a manifest, Windows' installer detection treats a program whose
// file name contains words like "update", "setup" or "install" as an
// installer, and refuses to start it without elevation
// (ERROR_ELEVATION_REQUIRED). spinui update runs the release it downloaded
// under a temporary name before moving it into place, and releases up to
// v0.2.7 named that file .spinui-update-*.exe, so a release has to carry the
// manifest for those versions to be able to update to it.
//
// The Go linker links every .syso in the main package into the executable,
// picking the one for the target by its _windows_<arch> suffix. They are
// committed, and go generate rewrites them from here.
package winres

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"fmt"
)

// Manifest asks Windows to run spinui.exe with the rights of whoever started
// it: never elevated, and never treated as an installer. It is the manifest
// Microsoft's own linker embeds by default.
const Manifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
</assembly>
`

// Arches are the Windows architectures SpinUI is released for.
var Arches = []string{"amd64", "arm64"}

// FileName is the .syso the Go linker uses for arch.
func FileName(arch string) string { return "spinui_windows_" + arch + ".syso" }

const (
	rtManifest = 24     // RT_MANIFEST
	manifestID = 1      // CREATEPROCESS_MANIFEST_RESOURCE_ID: the manifest Windows reads at start
	langEnUS   = 0x0409 // the language rc.exe and Microsoft's linker give it
	subdir     = 0x80000000

	symClassStatic = 3 // IMAGE_SYM_CLASS_STATIC: with type 0, a section's own symbol

	// Offsets in the .rsrc section built by Object.
	dataEntryOffset = 72
	manifestOffset  = 88
)

type resourceDirectory struct {
	Characteristics      uint32
	TimeDateStamp        uint32
	MajorVersion         uint16
	MinorVersion         uint16
	NumberOfNamedEntries uint16
	NumberOfIDEntries    uint16
}

type resourceDirectoryEntry struct {
	ID     uint32
	Offset uint32 // with subdir set, of another directory; otherwise of a data entry
}

type resourceDataEntry struct {
	DataRVA  uint32 // the section offset here; the linker adds the section's address
	Size     uint32
	CodePage uint32
	Reserved uint32
}

// Object returns a COFF object file for arch whose .rsrc section holds
// manifest as the program's manifest resource (RT_MANIFEST, ID 1).
func Object(arch, manifest string) ([]byte, error) {
	var machine, addr32NB uint16
	switch arch {
	case "amd64":
		machine, addr32NB = pe.IMAGE_FILE_MACHINE_AMD64, 0x0003 // IMAGE_REL_AMD64_ADDR32NB
	case "arm64":
		machine, addr32NB = pe.IMAGE_FILE_MACHINE_ARM64, 0x0002 // IMAGE_REL_ARM64_ADDR32NB
	case "386":
		machine, addr32NB = pe.IMAGE_FILE_MACHINE_I386, 0x0007 // IMAGE_REL_I386_DIR32NB
	default:
		return nil, fmt.Errorf("winres: no Windows machine type for %q", arch)
	}

	// The resource tree is type → name → language → data, one entry each.
	var rsrc bytes.Buffer
	write(&rsrc, resourceDirectory{NumberOfIDEntries: 1})
	write(&rsrc, resourceDirectoryEntry{ID: rtManifest, Offset: subdir | 24})
	write(&rsrc, resourceDirectory{NumberOfIDEntries: 1})
	write(&rsrc, resourceDirectoryEntry{ID: manifestID, Offset: subdir | 48})
	write(&rsrc, resourceDirectory{NumberOfIDEntries: 1})
	write(&rsrc, resourceDirectoryEntry{ID: langEnUS, Offset: dataEntryOffset})
	write(&rsrc, resourceDataEntry{DataRVA: manifestOffset, Size: uint32(len(manifest))})
	rsrc.WriteString(manifest)
	for rsrc.Len()%8 != 0 {
		rsrc.WriteByte(0)
	}
	data := rsrc.Bytes()

	const fileHeaderSize, sectionHeaderSize, relocSize = 20, 40, 10
	dataAt := uint32(fileHeaderSize + sectionHeaderSize)
	relocAt := dataAt + uint32(len(data))
	symbolsAt := relocAt + relocSize

	var obj bytes.Buffer
	write(&obj, pe.FileHeader{
		Machine:              machine,
		NumberOfSections:     1,
		PointerToSymbolTable: symbolsAt,
		NumberOfSymbols:      1,
	})
	write(&obj, pe.SectionHeader32{
		Name:                 name8(".rsrc"),
		SizeOfRawData:        uint32(len(data)),
		PointerToRawData:     dataAt,
		PointerToRelocations: relocAt,
		NumberOfRelocations:  1,
		Characteristics:      pe.IMAGE_SCN_CNT_INITIALIZED_DATA | pe.IMAGE_SCN_MEM_READ,
	})
	obj.Write(data)
	// The data entry must hold the manifest's address in the program, which
	// only the linker knows: relocate it against the section's symbol.
	write(&obj, pe.Reloc{VirtualAddress: dataEntryOffset, SymbolTableIndex: 0, Type: addr32NB})
	write(&obj, pe.COFFSymbol{
		Name:          name8(".rsrc"),
		SectionNumber: 1,
		StorageClass:  symClassStatic,
	})
	write(&obj, uint32(4)) // an empty string table: just its own size
	return obj.Bytes(), nil
}

// write appends v's fixed-size little-endian encoding; a bytes.Buffer can't fail.
func write(b *bytes.Buffer, v any) {
	_ = binary.Write(b, binary.LittleEndian, v)
}

func name8(s string) (n [8]uint8) {
	copy(n[:], s)
	return n
}
