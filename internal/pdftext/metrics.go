package pdftext

// Tables of the PDF format: what a byte or a glyph's name is as text, and how wide the letters
// of the fonts that files do not bring along are. Made from the font metrics Adobe publishes.

// windows and mac are bytes 128 to 255 of each encoding.
const windows = "€•‚ƒ„…†‡ˆ‰Š‹Œ•Ž••‘’“”•–—˜™š›œ•žŸ ¡¢£¤¥¦§¨©ª«¬-®¯°±²³´µ¶·¸¹º»¼½¾¿ÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖ×ØÙÚÛÜÝÞßàáâãäåæçèéêëìíîïðñòóôõö÷øùúûüýþÿ"
const mac = "ÄÅÇÉÑÖÜáàâäãåçéèêëíìîïñóòôöõúùûü†°¢£§•¶ß®©™´¨≠ÆØ∞±≤≥¥µ∂∑∏π∫ªºΩæø¿¡¬√ƒ≈∆«»… ÀÃÕŒœ–—“”‘’÷◊ÿŸ⁄€‹›ﬁﬂ‡·‚„‰ÂÊÁËÈÍÎÏÌÓÔÒÚÛÙıˆ˜¯˘˙˚¸˝˛ˇ"

// standard is what the built-in encoding has above 127.
var standard = map[byte]string{
	161: "¡", 162: "¢", 163: "£", 164: "⁄", 165: "¥", 166: "ƒ", 167: "§", 168: "¤", 169: "'", 170: "“", 171: "«", 172: "‹", 173: "›", 174: "fi", 175: "fl", 177: "–", 178: "†", 179: "‡", 180: "·", 182: "¶", 183: "•", 184: "‚", 185: "„", 186: "”", 187: "»", 188: "…", 189: "‰", 191: "¿", 193: "`", 194: "´", 195: "ˆ", 196: "˜", 197: "¯", 198: "˘", 199: "˙", 200: "¨", 202: "˚", 203: "¸", 205: "˝", 206: "˛", 207: "ˇ", 208: "—", 225: "Æ", 227: "ª", 233: "Ø", 234: "Œ", 235: "º", 241: "æ", 245: "ı", 249: "ø", 250: "œ", 251: "ß",
}

// glyphs are the names of letters that are not their own name.
var glyphs = map[string]string{
	"AE": "Æ", "Aacute": "Á", "Acircumflex": "Â", "Adieresis": "Ä", "Agrave": "À", "Aring": "Å",
	"Atilde": "Ã", "Ccedilla": "Ç", "Eacute": "É", "Ecircumflex": "Ê", "Edieresis": "Ë", "Egrave": "È",
	"Eth": "Ð", "Euro": "€", "Iacute": "Í", "Icircumflex": "Î", "Idieresis": "Ï", "Igrave": "Ì",
	"Ntilde": "Ñ", "OE": "Œ", "Oacute": "Ó", "Ocircumflex": "Ô", "Odieresis": "Ö", "Ograve": "Ò",
	"Oslash": "Ø", "Otilde": "Õ", "Scaron": "Š", "Thorn": "Þ", "Uacute": "Ú", "Ucircumflex": "Û",
	"Udieresis": "Ü", "Ugrave": "Ù", "Yacute": "Ý", "Ydieresis": "Ÿ", "Zcaron": "Ž", "aacute": "á",
	"acircumflex": "â", "acute": "´", "adieresis": "ä", "ae": "æ", "agrave": "à", "ampersand": "&",
	"aring": "å", "asciicircum": "^", "asciitilde": "~", "asterisk": "*", "at": "@", "atilde": "ã",
	"backslash": "\\", "bar": "|", "braceleft": "{", "braceright": "}", "bracketleft": "[", "bracketright": "]",
	"breve": "˘", "brokenbar": "¦", "bullet": "•", "caron": "ˇ", "ccedilla": "ç", "cedilla": "¸",
	"cent": "¢", "circumflex": "ˆ", "colon": ":", "comma": ",", "copyright": "©", "currency": "¤",
	"dagger": "†", "daggerdbl": "‡", "degree": "°", "dieresis": "¨", "divide": "÷", "dollar": "$",
	"dotaccent": "˙", "dotlessi": "ı", "eacute": "é", "ecircumflex": "ê", "edieresis": "ë", "egrave": "è",
	"eight": "8", "ellipsis": "…", "emdash": "—", "endash": "–", "equal": "=", "eth": "ð",
	"exclam": "!", "exclamdown": "¡", "five": "5", "florin": "ƒ", "four": "4", "fraction": "⁄",
	"germandbls": "ß", "grave": "`", "greater": ">", "guillemotleft": "«", "guillemotright": "»", "guilsinglleft": "‹",
	"guilsinglright": "›", "hungarumlaut": "˝", "hyphen": "-", "iacute": "í", "icircumflex": "î", "idieresis": "ï",
	"igrave": "ì", "less": "<", "logicalnot": "¬", "macron": "¯", "minus": "−", "mu": "µ",
	"multiply": "×", "nbspace": " ", "nine": "9", "ntilde": "ñ", "numbersign": "#", "oacute": "ó",
	"ocircumflex": "ô", "odieresis": "ö", "oe": "œ", "ogonek": "˛", "ograve": "ò", "one": "1",
	"onehalf": "½", "onequarter": "¼", "onesuperior": "¹", "ordfeminine": "ª", "ordmasculine": "º", "oslash": "ø",
	"otilde": "õ", "paragraph": "¶", "parenleft": "(", "parenright": ")", "percent": "%", "period": ".",
	"periodcentered": "·", "perthousand": "‰", "plus": "+", "plusminus": "±", "question": "?", "questiondown": "¿",
	"quotedbl": "\"", "quotedblbase": "„", "quotedblleft": "“", "quotedblright": "”", "quoteleft": "‘", "quoteright": "’",
	"quotesinglbase": "‚", "quotesingle": "'", "registered": "®", "ring": "˚", "scaron": "š", "section": "§",
	"semicolon": ";", "seven": "7", "sfthyphen": "-", "six": "6", "slash": "/", "space": " ",
	"sterling": "£", "thorn": "þ", "three": "3", "threequarters": "¾", "threesuperior": "³", "tilde": "˜",
	"trademark": "™", "two": "2", "twosuperior": "²", "uacute": "ú", "ucircumflex": "û", "udieresis": "ü",
	"ugrave": "ù", "underscore": "_", "yacute": "ý", "ydieresis": "ÿ", "yen": "¥", "zcaron": "ž",
	"zero": "0",
}

// widths of the letters 32 to 126, in thousandths of the size.
var widths = map[string][95]float64{
	"helvetica":      {278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556, 1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556, 333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584},
	"helvetica-bold": {278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611, 975, 722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 333, 278, 333, 584, 556, 333, 556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611, 611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, 389, 280, 389, 584},
	"times":          {250, 333, 408, 500, 500, 833, 778, 180, 333, 333, 500, 564, 250, 333, 250, 278, 500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 278, 278, 564, 564, 564, 444, 921, 722, 667, 667, 722, 611, 556, 722, 722, 333, 389, 722, 611, 889, 722, 722, 556, 722, 667, 556, 611, 722, 722, 944, 722, 722, 611, 333, 278, 333, 469, 500, 333, 444, 500, 444, 500, 444, 333, 500, 500, 278, 278, 500, 278, 778, 500, 500, 500, 500, 333, 389, 278, 500, 500, 722, 500, 500, 444, 480, 200, 480, 541},
	"times-bold":     {250, 333, 555, 500, 500, 1000, 833, 278, 333, 333, 500, 570, 250, 333, 250, 278, 500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 333, 333, 570, 570, 570, 500, 930, 722, 667, 722, 722, 667, 611, 778, 778, 389, 500, 778, 667, 944, 722, 778, 611, 778, 722, 556, 667, 722, 722, 1000, 722, 722, 667, 333, 278, 333, 581, 500, 333, 500, 556, 444, 556, 444, 333, 500, 556, 278, 333, 556, 278, 833, 556, 500, 556, 556, 444, 389, 333, 556, 500, 722, 500, 500, 444, 394, 220, 394, 520},
}
