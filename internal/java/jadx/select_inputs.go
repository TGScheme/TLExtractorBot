package jadx

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/Laky-64/gologging"
)

type dexFile struct {
	name string
	data []byte
}

func selectInputs(apk, dexDir string, packages []string) []string {
	prefixes := make([]string, 0, len(packages))
	for _, pkg := range packages {
		prefixes = append(prefixes, "L"+strings.ReplaceAll(pkg, ".", "/")+"/")
	}
	inputs, err := extractDexInputs(apk, dexDir, prefixes)
	if err != nil {
		gologging.Warn("jadx: decompiling the whole apk:", err)
		return []string{apk}
	}
	return inputs
}

func extractDexInputs(apk, dexDir string, prefixes []string) ([]string, error) {
	dexes, err := readDexes(apk)
	if err != nil {
		return nil, err
	}
	if err = os.RemoveAll(dexDir); err != nil {
		return nil, err
	}
	if err = os.MkdirAll(dexDir, os.ModePerm); err != nil {
		return nil, err
	}
	defs := make([][]classDef, len(dexes))
	hierarchy := make(map[string]classDef)
	for i, dex := range dexes {
		if defs[i], err = readClassDefs(dex.data); err != nil {
			return nil, fmt.Errorf("%s: %w", dex.name, err)
		}
		for _, def := range defs[i] {
			hierarchy[def.name] = def
		}
	}
	scheme := schemeClasses(hierarchy)
	var inputs, names []string
	for i, dex := range dexes {
		defined := 0
		for _, def := range defs[i] {
			if scheme[def.name] || hasAnyPrefix(def.name, prefixes) {
				defined++
			}
		}
		if defined == 0 {
			continue
		}
		target := path.Join(dexDir, dex.name)
		if err = os.WriteFile(target, dex.data, 0o644); err != nil {
			return nil, err
		}
		inputs = append(inputs, target)
		names = append(names, fmt.Sprintf("%s (%d classes)", dex.name, defined))
	}
	if len(inputs) == 0 {
		return nil, fmt.Errorf("no dex defines %s", strings.Join(prefixes, ", "))
	}
	gologging.Info(fmt.Sprintf("jadx: decompiling %s out of %d dex files", strings.Join(names, ", "), len(dexes)))
	return inputs, nil
}

func hasAnyPrefix(name string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func readDexes(apk string) ([]dexFile, error) {
	archive, err := zip.OpenReader(apk)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = archive.Close()
	}()
	var dexes []dexFile
	for _, file := range archive.File {
		if path.Dir(file.Name) != "." || !strings.HasPrefix(file.Name, "classes") || !strings.HasSuffix(file.Name, ".dex") {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil {
			return nil, err
		}
		dexes = append(dexes, dexFile{name: file.Name, data: data})
	}
	if len(dexes) == 0 {
		return nil, errors.New("no dex file in the apk")
	}
	return dexes, nil
}

type classDef struct {
	name       string
	parent     string
	interfaces []string
}

const (
	tlObjectDescriptor       = "Lorg/telegram/tgnet/TLObject;"
	tlDeserializerDescriptor = "Lorg/telegram/tgnet/Vector$TLDeserializer;"
	tlEnumDescriptor         = "Lorg/telegram/tgnet/TLEnum;"
	noIndex                  = 0xffffffff
)

func schemeClasses(hierarchy map[string]classDef) map[string]bool {
	known := make(map[string]bool, len(hierarchy))
	var isScheme func(name string) bool
	isScheme = func(name string) bool {
		if result, ok := known[name]; ok {
			return result
		}
		known[name] = false
		def, ok := hierarchy[name]
		if !ok {
			return false
		}
		result := def.parent == tlObjectDescriptor || slices.Contains(def.interfaces, tlDeserializerDescriptor) || slices.Contains(def.interfaces, tlEnumDescriptor) || isScheme(def.parent)
		known[name] = result
		return result
	}
	for name := range hierarchy {
		isScheme(name)
	}
	return known
}

func readClassDefs(data []byte) ([]classDef, error) {
	if len(data) < 0x70 || !bytes.HasPrefix(data, []byte("dex\n")) {
		return nil, errors.New("invalid dex header")
	}
	var err error
	u32 := func(offset uint64) uint32 {
		if err != nil || offset+4 > uint64(len(data)) {
			err = errors.New("offset out of bounds")
			return 0
		}
		return binary.LittleEndian.Uint32(data[offset:])
	}
	u16 := func(offset uint64) uint32 {
		if err != nil || offset+2 > uint64(len(data)) {
			err = errors.New("offset out of bounds")
			return 0
		}
		return uint32(binary.LittleEndian.Uint16(data[offset:]))
	}
	stringIDs, typeCount, typeIDs := uint64(u32(0x3c)), u32(0x40), uint64(u32(0x44))
	classCount, classDefs := u32(0x60), uint64(u32(0x64))
	typeName := func(typeIdx uint32) string {
		if err != nil {
			return ""
		}
		if typeIdx >= typeCount {
			err = errors.New("type index out of bounds")
			return ""
		}
		offset := uint64(u32(stringIDs + uint64(u32(typeIDs+uint64(typeIdx)*4))*4))
		for offset < uint64(len(data)) && data[offset]&0x80 != 0 {
			offset++
		}
		offset++
		end := bytes.IndexByte(data[min(offset, uint64(len(data))):], 0)
		if err == nil && end < 0 {
			err = errors.New("string offset out of bounds")
		}
		if err != nil {
			return ""
		}
		return string(data[offset : offset+uint64(end)])
	}
	defs := make([]classDef, 0, classCount)
	for i := range uint64(classCount) {
		base := classDefs + i*32
		def := classDef{name: typeName(u32(base))}
		if parent := u32(base + 8); parent != noIndex {
			def.parent = typeName(parent)
		}
		if list := uint64(u32(base + 12)); list != 0 {
			size := u32(list)
			for j := range uint64(size) {
				def.interfaces = append(def.interfaces, typeName(u16(list+4+j*2)))
			}
		}
		if err != nil {
			return nil, err
		}
		defs = append(defs, def)
	}
	return defs, nil
}
