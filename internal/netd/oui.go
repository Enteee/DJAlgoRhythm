package netd

import (
	"bufio"
	"io"
	"strings"
)

// VendorLookup names the maker of a MAC address.
type VendorLookup interface {
	Vendor(mac string) string
}

// OUI maps the first three bytes of a MAC ("54:60:09") to the registered
// organization, from the IEEE list that hwdata ships as oui.txt.
type OUI map[string]string

// ouiPrefixLen is the length of "54:60:09".
const ouiPrefixLen = 8

// ParseOUI reads the IEEE oui.txt format, whose useful lines look like
//
//	54-60-09   (hex)		Google, Inc.
//
// and ignores everything else.
func ParseOUI(r io.Reader) OUI {
	oui := OUI{}

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()

		prefix, rest, ok := strings.Cut(line, "(hex)")
		if !ok {
			continue
		}

		key := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(prefix), "-", ":"))
		name := strings.TrimSpace(rest)
		if len(key) != ouiPrefixLen || name == "" {
			continue
		}

		oui[key] = name
	}

	return oui
}

// Vendor returns the organization for a normalised MAC, or "".
func (o OUI) Vendor(mac string) string {
	if len(mac) < ouiPrefixLen {
		return ""
	}

	return o[mac[:ouiPrefixLen]]
}
