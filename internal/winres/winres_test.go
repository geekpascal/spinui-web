package winres

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManifestRunsAsTheInvoker(t *testing.T) {
	dec := xml.NewDecoder(strings.NewReader(Manifest))
	for {
		if _, err := dec.Token(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatalf("manifest is not well-formed XML: %v", err)
		}
	}
	if !strings.Contains(Manifest, `<requestedExecutionLevel level="asInvoker"`) {
		t.Fatal("manifest does not ask to run as the invoker")
	}
}

// TestObjectHoldsTheManifest reads each object back the way a linker would:
// one .rsrc section, the data entry relocated against the section's symbol,
// and RT_MANIFEST/1 leading to the manifest's bytes.
func TestObjectHoldsTheManifest(t *testing.T) {
	machines := map[string]uint16{
		"amd64": pe.IMAGE_FILE_MACHINE_AMD64,
		"arm64": pe.IMAGE_FILE_MACHINE_ARM64,
		"386":   pe.IMAGE_FILE_MACHINE_I386,
	}
	for arch, machine := range machines {
		t.Run(arch, func(t *testing.T) {
			obj, err := Object(arch, Manifest)
			if err != nil {
				t.Fatal(err)
			}
			f, err := pe.NewFile(bytes.NewReader(obj))
			if err != nil {
				t.Fatalf("not a COFF object: %v", err)
			}
			if f.Machine != machine {
				t.Fatalf("machine %#x, want %#x", f.Machine, machine)
			}
			if len(f.Sections) != 1 || f.Sections[0].Name != ".rsrc" {
				t.Fatalf("sections %v, want just .rsrc", f.Sections)
			}
			sect := f.Sections[0]
			if want := uint32(pe.IMAGE_SCN_CNT_INITIALIZED_DATA | pe.IMAGE_SCN_MEM_READ); sect.Characteristics != want {
				t.Fatalf("section flags %#x, want %#x (the Go linker refuses others)", sect.Characteristics, want)
			}
			if len(f.COFFSymbols) != 1 {
				t.Fatalf("%d symbols, want 1", len(f.COFFSymbols))
			}
			if name, _ := f.COFFSymbols[0].FullName(f.StringTable); name != ".rsrc" || f.COFFSymbols[0].SectionNumber != 1 {
				t.Fatalf("symbol %q in section %d, want .rsrc in 1", name, f.COFFSymbols[0].SectionNumber)
			}
			if len(sect.Relocs) != 1 || sect.Relocs[0].VirtualAddress != dataEntryOffset || sect.Relocs[0].SymbolTableIndex != 0 {
				t.Fatalf("relocations %+v, want one at the data entry against symbol 0", sect.Relocs)
			}

			data, err := sect.Data()
			if err != nil {
				t.Fatal(err)
			}
			at := uint32(0)
			for _, id := range []uint32{rtManifest, manifestID, langEnUS} {
				entries := binary.LittleEndian.Uint16(data[at+14:])
				if entries != 1 {
					t.Fatalf("directory at %d has %d entries, want 1", at, entries)
				}
				if got := binary.LittleEndian.Uint32(data[at+16:]); got != id {
					t.Fatalf("directory at %d lists ID %d, want %d", at, got, id)
				}
				at = binary.LittleEndian.Uint32(data[at+20:]) &^ subdir
			}
			off := binary.LittleEndian.Uint32(data[at:])
			size := binary.LittleEndian.Uint32(data[at+4:])
			if got := string(data[off : off+size]); got != Manifest {
				t.Fatalf("resource holds %q, want the manifest", got)
			}
		})
	}
}

func TestObjectRefusesUnknownArches(t *testing.T) {
	if _, err := Object("riscv64", Manifest); err == nil {
		t.Fatal("want an error for an architecture Windows doesn't run")
	}
}

// TestCommittedObjectsAreCurrent keeps the .syso files next to main.go in
// step with this package.
func TestCommittedObjectsAreCurrent(t *testing.T) {
	for _, arch := range Arches {
		want, err := Object(arch, Manifest)
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join("..", "..", FileName(arch)))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s is missing or out of date: run go generate in the repository root", FileName(arch))
		}
	}
}
