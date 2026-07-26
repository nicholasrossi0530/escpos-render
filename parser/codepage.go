package parser

import "golang.org/x/text/encoding/charmap"

// codepages maps ESC t page numbers to character tables, following the
// page list on the Epson ESC/POS command reference for ESC t. Only
// pages with a table in x/text are mapped; selecting any other page is
// recorded in the document and decodes high bytes as U+FFFD rather
// than corrupting them with a wrong table.
var codepages = map[int]struct {
	name string
	cm   *charmap.Charmap
}{
	0:  {"CP437", charmap.CodePage437},
	2:  {"CP850", charmap.CodePage850},
	3:  {"CP860", charmap.CodePage860},
	4:  {"CP863", charmap.CodePage863},
	5:  {"CP865", charmap.CodePage865},
	16: {"Windows-1252", charmap.Windows1252},
	17: {"CP866", charmap.CodePage866},
	18: {"CP852", charmap.CodePage852},
	19: {"CP858", charmap.CodePage858},
	36: {"CP862", charmap.CodePage862},
	40: {"ISO-8859-15", charmap.ISO8859_15},
	45: {"Windows-1250", charmap.Windows1250},
	46: {"Windows-1251", charmap.Windows1251},
	47: {"Windows-1253", charmap.Windows1253},
	48: {"Windows-1254", charmap.Windows1254},
	49: {"Windows-1255", charmap.Windows1255},
	50: {"Windows-1256", charmap.Windows1256},
	51: {"Windows-1257", charmap.Windows1257},
	52: {"Windows-1258", charmap.Windows1258},
}

// decodeByte translates one byte in the current code page. Bytes 0x20
// to 0x7F are identical across pages per the ESC t reference; high
// bytes go through the page table, or U+FFFD for unmapped pages.
func (p *parser) decodeByte(b byte) rune {
	if cp, ok := codepages[p.page]; ok {
		return cp.cm.DecodeByte(b)
	}
	if b < 0x80 {
		return charmap.CodePage437.DecodeByte(b)
	}
	return '�'
}

// codepageName resolves a page number for the Codepage element.
func codepageName(page int) string {
	if cp, ok := codepages[page]; ok {
		return cp.name
	}
	return "unmapped"
}
