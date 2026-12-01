package output

import (
	"encoding/binary"
	"unicode/utf16"
)

// dropFilesHeader is the size of Windows' DROPFILES structure: pFiles, the point pt, fNC and fWide, four bytes each but pt's eight.
const dropFilesHeader = 20

// dropFiles returns the CF_HDROP clipboard data naming paths: a DROPFILES header saying the list follows it in UTF-16, then each path in UTF-16LE ending in a NUL, and one more NUL ending the list. It is a pure function so that every platform tests it.
func dropFiles(paths []string) []byte {
	units := 1
	for _, p := range paths {
		units += len(utf16.Encode([]rune(p))) + 1
	}
	b := make([]byte, dropFilesHeader, dropFilesHeader+2*units)
	binary.LittleEndian.PutUint32(b[0:], dropFilesHeader) // pFiles: the list's offset
	binary.LittleEndian.PutUint32(b[16:], 1)              // fWide: the list is UTF-16
	for _, p := range paths {
		for _, u := range utf16.Encode([]rune(p)) {
			b = binary.LittleEndian.AppendUint16(b, u)
		}
		b = binary.LittleEndian.AppendUint16(b, 0)
	}
	return binary.LittleEndian.AppendUint16(b, 0)
}
